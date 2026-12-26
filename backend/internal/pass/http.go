package pass

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

const pageSize = 50

// passIP limits how often one address can open passes. It is wide, because the visitors in one
// lobby share an address and each open pass asks twice a minute. Guessing is hopeless anyway:
// a token has 256 bits.
var passIP = ratelimit.Rule{Name: "pass-ip", Limit: 1000, Window: 5 * time.Minute}

// PublicRoutes serves whoever holds a pass.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Method(http.MethodGet, "/public/passes/{passToken}", httpx.Handler(s.publicGet))
	r.Method(http.MethodGet, "/public/passes/{passToken}/pdf", httpx.Handler(s.publicPDF))
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/reception/passes", httpx.Handler(s.list))
	r.Method(http.MethodGet, "/reception/bookings/{id}/passes", httpx.Handler(s.ofBooking))
	r.Method(http.MethodPost, "/reception/bookings/{id}/passes", httpx.Handler(s.handleGive))
	r.Method(http.MethodPost, "/reception/passes/{id}/revoke", httpx.Handler(s.handleRevoke))
	r.Method(http.MethodPost, "/reception/passes/{id}/print", httpx.Handler(s.handlePrint))
	r.Method(http.MethodGet, "/admin/pass-templates", httpx.Handler(s.templates))
	r.Method(http.MethodPost, "/admin/pass-templates", httpx.Handler(s.handleCreateTemplate))
	r.Method(http.MethodPost, "/admin/pass-templates/preview", httpx.Handler(s.handlePreview))
	r.Method(http.MethodPut, "/admin/pass-templates/{id}", httpx.Handler(s.handleUpdateTemplate))
	r.Method(http.MethodDelete, "/admin/pass-templates/{id}", httpx.Handler(s.handleDeleteTemplate))
	r.Method(http.MethodGet, "/admin/pass-policy", httpx.Handler(s.getPolicy))
	r.Method(http.MethodPut, "/admin/pass-policy", httpx.Handler(s.setPolicy))
}

// holder is what the holder of a pass sees of it. It has no contact details, no photo and
// nothing about an identity document but whether reception has checked it.
type holder struct {
	Number       string       `json:"number"`
	FullName     string       `json:"full_name"`
	Organization *string      `json:"organization"`
	Host         string       `json:"meeting_person"`
	Location     locationView `json:"location"`
	Start        time.Time    `json:"scheduled_start"`
	End          time.Time    `json:"scheduled_end"`
	ValidFrom    time.Time    `json:"valid_from"`
	ValidUntil   time.Time    `json:"valid_until"`
}

type locationView struct {
	Name     string          `json:"name"`
	Address  json.RawMessage `json:"address"`
	Timezone string          `json:"timezone"`
}

type publicView struct {
	State State `json:"state"`
	// Cause says why a pass was withdrawn. What staff wrote about it stays with them.
	Cause  *string `json:"revoke_cause"`
	Tenant struct {
		Name       string  `json:"name"`
		BrandColor *string `json:"brand_color"`
	} `json:"tenant"`
	// Pass is empty once the pass is over: an old link or a photo of an old code then says
	// nothing about anybody.
	Pass *holder `json:"pass"`
}

func (s *Service) byToken(r *http.Request) (tenantID uuid.UUID, found Record, err error) {
	if err := s.Limiter.Check(r.Context(), passIP, audit.RequestFrom(r.Context()).IP.String()); err != nil {
		return uuid.Nil, found, err
	}
	token := chi.URLParam(r, "passToken")
	tenantID, ok := secrets.TokenTenant(token)
	if !ok {
		return uuid.Nil, found, apperr.NotFound
	}
	err = s.DB.InTenant(r.Context(), tenantID, func(q *db.Queries) (err error) {
		found, err = s.Find(r.Context(), q, tenantID, token)
		return err
	})
	return tenantID, found, err
}

func (s *Service) publicGet(w http.ResponseWriter, r *http.Request) error {
	_, found, err := s.byToken(r)
	if err != nil {
		return err
	}
	v := publicView{State: Check(found, s.Now()), Cause: found.RevokeCause}
	v.Tenant.Name, v.Tenant.BrandColor = found.TenantName, found.BrandColor
	if v.State.shows() {
		v.Pass = &holder{
			Number: found.PassNumber, FullName: found.FullName, Organization: found.Organization, Host: found.HostName,
			Location: locationView{Name: found.LocationName, Address: found.Address, Timezone: found.Timezone},
			Start:    found.ScheduledStart, End: found.ScheduledEnd, ValidFrom: found.ValidFrom, ValidUntil: found.ValidUntil,
		}
	}
	httpx.WriteJSON(w, http.StatusOK, v)
	return nil
}

func (s *Service) publicPDF(w http.ResponseWriter, r *http.Request) error {
	tenantID, found, err := s.byToken(r)
	if err != nil {
		return err
	}
	if !Check(found, s.Now()).shows() {
		return errNotActive
	}
	file, err := s.sheet(tenantID, found)
	if err != nil {
		return err
	}
	return writePDF(w, file, "visitor-pass-"+found.PassNumber)
}

func writePDF(w http.ResponseWriter, file []byte, name string) error {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pdf"`, name))
	w.Header().Set("Content-Length", strconv.Itoa(len(file)))
	_, err := w.Write(file) //nolint:gosec // It is a PDF file by its content type, and browsers are told not to guess.
	return err
}

type passView struct {
	ID          uuid.UUID `json:"id"`
	Number      string    `json:"number"`
	State       State     `json:"state"`
	ValidFrom   time.Time `json:"valid_from"`
	ValidUntil  time.Time `json:"valid_until"`
	RevokeCause *string   `json:"revoke_cause"`
}

type issuedView struct {
	passView
	BookingID uuid.UUID `json:"booking_id"`
	FullName  string    `json:"full_name"`
	Host      string    `json:"meeting_person"`
	Location  string    `json:"location_name"`
	Timezone  string    `json:"timezone"`
}

var listed = []string{"active", "consumed", "expired", "revoked"}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.PassRead) {
		return apperr.Forbidden
	}
	where, query := p.Grants.Reach(rbac.PassRead), r.URL.Query()
	params := db.ListPassesParams{
		TenantID: p.TenantID, Everywhere: where.Everywhere, InLocations: where.Locations, InCompanies: where.Companies, Now: s.Now(), PageSize: pageSize + 1,
		Search: strings.Join(strings.Fields(query.Get("search")), " "), Status: query.Get("status"),
	}
	if params.Status != "" && !slices.Contains(listed, params.Status) {
		return apperr.Problems{"status": "Unknown status."}.Err()
	}
	var err error
	if params.BeforeTime, params.BeforeID, err = httpx.DecodeTimeCursor(query.Get("cursor")); err != nil {
		return err
	}
	page := httpx.Page[issuedView]{Items: []issuedView{}}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListPasses(r.Context(), params)
		if err != nil {
			return fmt.Errorf("list passes: %w", err)
		}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[pageSize-1]
			page.NextCursor = httpx.EncodeCursor(last.ValidFrom.Format(time.RFC3339Nano), last.ID.String())
		}
		for _, row := range rows {
			state := Check(Record{
				Status: row.Status, TenantStatus: "active", BookingStatus: row.BookingStatus, IdentityReviewStatus: row.IdentityReviewStatus,
				ValidFrom: row.ValidFrom, ValidUntil: row.ValidUntil, LeftAt: row.LeftAt,
			}, params.Now)
			page.Items = append(page.Items, issuedView{
				passView:  passView{ID: row.ID, Number: row.PassNumber, State: state, ValidFrom: row.ValidFrom, ValidUntil: row.ValidUntil, RevokeCause: row.RevokeCause},
				BookingID: row.BookingID, FullName: row.FullName, Host: row.HostName, Location: row.LocationName, Timezone: row.Timezone,
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

type eventView struct {
	Action string    `json:"action"`
	Number string    `json:"number"`
	Reason *string   `json:"reason"`
	By     *string   `json:"by"`
	At     time.Time `json:"at"`
}

type personView struct {
	ID       uuid.UUID   `json:"booking_visitor_id"`
	FullName string      `json:"full_name"`
	Pass     *passView   `json:"pass"`
	CanIssue bool        `json:"can_issue"`
	History  []eventView `json:"history"`
}

func (s *Service) ofBooking(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if !p.Grants.CanSomewhere(rbac.PassRead) {
		return apperr.Forbidden
	}
	out := struct {
		Items []personView `json:"items"`
	}{Items: []personView{}}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		b, err := q.GetBookingPlace(r.Context(), db.GetBookingPlaceParams{TenantID: p.TenantID, ID: id})
		if database.IsNotFound(err) || err == nil && !p.Grants.Can(rbac.PassRead, rbac.Resource{CompanyID: b.CompanyID, LocationID: b.LocationID}) {
			return apperr.NotFound
		}
		if err != nil {
			return fmt.Errorf("find booking: %w", err)
		}
		people, err := q.ListPeoplePasses(r.Context(), db.ListPeoplePassesParams{TenantID: p.TenantID, BookingID: id})
		if err != nil {
			return fmt.Errorf("list people: %w", err)
		}
		history, err := q.ListPassHistory(r.Context(), db.ListPassHistoryParams{TenantID: p.TenantID, BookingID: id})
		if err != nil {
			return fmt.Errorf("list history: %w", err)
		}
		now := s.Now()
		may := p.Grants.Can(rbac.PassIssue, rbac.Resource{CompanyID: b.CompanyID, LocationID: b.LocationID})
		for _, person := range people {
			v := personView{ID: person.ID, FullName: person.FullName, History: []eventView{}}
			v.CanIssue = may && b.Status == "approved" && person.CheckedInAt == nil && now.Before(b.ScheduledEnd)
			if person.PassID != nil {
				v.Pass = &passView{ID: *person.PassID, Number: *person.PassNumber, ValidFrom: *person.ValidFrom, ValidUntil: *person.ValidUntil, RevokeCause: person.RevokeCause}
				v.Pass.State = Check(Record{
					Status: *person.PassStatus, TenantStatus: "active", BookingStatus: b.Status, IdentityReviewStatus: person.IdentityReviewStatus,
					ValidFrom: *person.ValidFrom, ValidUntil: *person.ValidUntil, LeftAt: person.LeftAt,
				}, now)
			}
			for _, h := range history {
				if h.BookingVisitorID == person.ID {
					v.History = append(v.History, eventView{Action: h.Action, Number: h.PassNumber, Reason: h.Reason, By: h.ActorName, At: h.CreatedAt})
				}
			}
			out.Items = append(out.Items, v)
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleGive(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		PersonID uuid.UUID `json:"booking_visitor_id"`
		Reason   *string   `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	passID, err := s.give(r.Context(), rbac.FromContext(r.Context()), id, in.PersonID, in.Reason)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]uuid.UUID{"id": passID})
	return nil
}

func (s *Service) handleRevoke(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.withdraw(r.Context(), rbac.FromContext(r.Context()), id, in.Reason); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handlePrint(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Document string `json:"document"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	file, number, err := s.print(r.Context(), rbac.FromContext(r.Context()), id, in.Document)
	if err != nil {
		return err
	}
	return writePDF(w, file, "visitor-"+in.Document+"-"+number)
}

type templateView struct {
	ID uuid.UUID `json:"id"`
	Template
	Version   int32     `json:"version"`
	ChangedAt time.Time `json:"changed_at"`
}

func (s *Service) templates(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.PassTemplateManage, rbac.Resource{}); err != nil {
		return err
	}
	out := struct {
		Items    []templateView `json:"items"`
		Standard Layout         `json:"standard"`
	}{Items: []templateView{}, Standard: Standard}
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListPassTemplates(r.Context(), db.ListPassTemplatesParams{TenantID: p.TenantID})
		if err != nil {
			return fmt.Errorf("list templates: %w", err)
		}
		for _, row := range rows {
			layout, err := readLayout(row.Layout)
			if err != nil {
				return err
			}
			out.Items = append(out.Items, templateView{
				ID: row.ID, Template: Template{Name: row.Name, IsDefault: row.IsDefault, Layout: layout}, Version: row.Version, ChangedAt: row.ChangedAt,
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleCreateTemplate(w http.ResponseWriter, r *http.Request) error {
	var in Template
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	id, err := s.saveTemplate(r.Context(), rbac.FromContext(r.Context()), uuid.Nil, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
	return nil
}

func (s *Service) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in Template
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if _, err := s.saveTemplate(r.Context(), rbac.FromContext(r.Context()), id, in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.deleteTemplate(r.Context(), rbac.FromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// handlePreview draws a card for an invented visitor, with a design that need not be saved.
func (s *Service) handlePreview(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.PassTemplateManage, rbac.Resource{}); err != nil {
		return err
	}
	var layout Layout
	if err := httpx.DecodeJSON(w, r, &layout); err != nil {
		return err
	}
	problems := apperr.Problems{}
	layout.check(problems)
	if err := problems.Err(); err != nil {
		return err
	}
	var tenant db.GetPublicTenantConfigRow
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		tenant, err = q.GetPublicTenantConfig(r.Context(), p.TenantID)
		return err
	}); err != nil {
		return fmt.Errorf("read tenant: %w", err)
	}
	facts, err := s.example(tenant.Name, value(tenant.BrandColor))
	if err != nil {
		return err
	}
	page, err := Card(facts, layout)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	_, err = w.Write(page.SVG("Example of the visitor card"))
	return err
}

type policyView struct {
	EarlyEntryMinutes int32 `json:"early_entry_minutes"`
	GraceMinutes      int32 `json:"grace_minutes"`
	// LateMinutes is how long after the end of a visit somebody inside counts as late.
	LateMinutes int32 `json:"late_minutes"`
}

func (s *Service) getPolicy(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	var row db.GetPassPolicyRow
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		row, err = q.GetPassPolicy(r.Context(), p.TenantID)
		return err
	}); err != nil {
		return fmt.Errorf("read policy: %w", err)
	}
	httpx.WriteJSON(w, http.StatusOK, policyView{row.PassEarlyEntryMinutes, row.PassGraceMinutes, row.DelayedCheckoutMinutes})
	return nil
}

// setPolicy changes how long new passes are valid. Passes that exist keep their times.
func (s *Service) setPolicy(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	var in policyView
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	problems := apperr.Problems{}
	const day = 24 * 60
	problems.Check(in.EarlyEntryMinutes >= 0 && in.EarlyEntryMinutes <= day, "early_entry_minutes", "Enter a number of minutes from 0 to 1440.")
	problems.Check(in.GraceMinutes >= 0 && in.GraceMinutes <= day, "grace_minutes", "Enter a number of minutes from 0 to 1440.")
	problems.Check(in.LateMinutes >= 0 && in.LateMinutes <= day, "late_minutes", "Enter a number of minutes from 0 to 1440.")
	if err := problems.Err(); err != nil {
		return err
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		old, err := q.LockPassPolicy(r.Context(), p.TenantID)
		if err != nil {
			return fmt.Errorf("lock policy: %w", err)
		}
		if err := q.UpdatePassPolicy(r.Context(), db.UpdatePassPolicyParams{
			TenantID: p.TenantID, PassEarlyEntryMinutes: in.EarlyEntryMinutes, PassGraceMinutes: in.GraceMinutes, DelayedCheckoutMinutes: in.LateMinutes,
		}); err != nil {
			return fmt.Errorf("update policy: %w", err)
		}
		return audit.Record(r.Context(), q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "settings.pass_policy_updated", ResourceType: "tenant", ResourceID: p.TenantID,
			Before: policyView{old.PassEarlyEntryMinutes, old.PassGraceMinutes, old.DelayedCheckoutMinutes}, After: in,
		})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
