package gate

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

const pageSize = 50

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/gate/gates", httpx.Handler(s.stations))
	r.Method(http.MethodPost, "/gate/scan/validate", httpx.Handler(s.handleValidate))
	r.Method(http.MethodPost, "/gate/entry/authorize", s.authorizeHandler(entry, rbac.GateEntryAuthorize))
	r.Method(http.MethodPost, "/gate/exit/authorize", s.authorizeHandler(exit, rbac.GateExitAuthorize))
	r.Method(http.MethodPost, "/gate/manual-exception", httpx.Handler(s.handleException))
	r.Method(http.MethodGet, "/gate/current-inside", httpx.Handler(s.inside))
	r.Method(http.MethodGet, "/gate/emergency-register", httpx.Handler(s.register))
	r.Method(http.MethodGet, "/gate/events", httpx.Handler(s.events))
	r.Method(http.MethodGet, "/employee/visitors/inside", httpx.Handler(s.ownInside))
	r.Method(http.MethodGet, "/reception/dashboard", httpx.Handler(s.dashboard))
	r.Method(http.MethodGet, "/reception/dashboard/comparison", httpx.Handler(s.comparison))
}

type stationView struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Type         string    `json:"gate_type"`
	LocationID   uuid.UUID `json:"location_id"`
	LocationName string    `json:"location_name"`
	Timezone     string    `json:"timezone"`
	// Allowed says that the signed-in person can scan here with the device in use.
	Allowed bool `json:"allowed"`
}

// stations lists the gates that somebody works at, or whose devices they look after.
func (s *Service) stations(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.GateScan) && !p.Grants.CanSomewhere(rbac.DeviceManage) {
		return apperr.Forbidden
	}
	out := struct {
		DeviceStatus *string       `json:"device_status"`
		Items        []stationView `json:"items"`
	}{Items: []stationView{}}
	if p.DeviceID != nil {
		out.DeviceStatus = &p.DeviceStatus
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListStations(r.Context(), db.ListStationsParams{TenantID: p.TenantID, DeviceID: p.DeviceID})
		if err != nil {
			return fmt.Errorf("list gates: %w", err)
		}
		for _, row := range rows {
			here := rbac.Resource{CompanyID: row.CompanyID, LocationID: row.LocationID, GateID: row.ID}
			scans := p.Grants.Can(rbac.GateScan, here)
			if !scans && !p.Grants.Can(rbac.DeviceManage, here) {
				continue
			}
			out.Items = append(out.Items, stationView{
				ID: row.ID, Name: row.Name, Type: row.GateType, LocationID: row.LocationID, LocationName: row.LocationName, Timezone: row.Timezone,
				Allowed: scans && row.DeviceAllowed,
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

// person is what somebody at a gate needs to recognize a visitor and to know what they are
// here for. Contacts and documents are not part of it.
type person struct {
	PassNumber   string     `json:"pass_number"`
	FullName     string     `json:"full_name"`
	Organization *string    `json:"organization"`
	Category     *string    `json:"category"`
	PhotoURL     *string    `json:"photo_url"`
	Host         string     `json:"meeting_person"`
	Department   *string    `json:"department"`
	Purpose      string     `json:"purpose"`
	Identity     string     `json:"identity_status"`
	Start        time.Time  `json:"scheduled_start"`
	End          time.Time  `json:"scheduled_end"`
	ValidFrom    time.Time  `json:"valid_from"`
	ValidUntil   time.Time  `json:"valid_until"`
	InAt         *time.Time `json:"checked_in_at"`
	// Watch asks the operator to call their supervisor before they decide.
	Watch bool `json:"watch"`
}

type preview struct {
	Decision string  `json:"decision"`
	Code     Code    `json:"reason_code"`
	Message  *string `json:"message"`
	// LocationName is where the pass is for.
	LocationName *string `json:"location_name"`
	Timezone     *string `json:"timezone"`
	// Visitor is empty for an unknown code, and for a pass of another location.
	Visitor *person `json:"visitor"`
}

func (s *Service) show(ctx context.Context, q *db.Queries, tenantID uuid.UUID, r pass.Record, code Code) (*preview, error) {
	out := &preview{Decision: "requires_operator_confirmation", Code: code}
	if message, refused := messages[code]; refused {
		out.Decision, out.Message = "denied", &message
	}
	if code == Unknown {
		return out, nil
	}
	out.LocationName, out.Timezone = &r.LocationName, &r.Timezone
	if code == WrongLocation {
		return out, nil
	}
	restriction, err := q.VisitorRestriction(ctx, db.VisitorRestrictionParams{TenantID: tenantID, VisitorID: r.VisitorID, Now: s.Now()})
	if err != nil {
		return nil, fmt.Errorf("look for a restriction: %w", err)
	}
	photo, err := s.photo(ctx, r.PhotoKey)
	if err != nil {
		return nil, err
	}
	out.Visitor = &person{
		PassNumber: r.PassNumber, FullName: r.FullName, Organization: r.Organization, Category: r.Category, PhotoURL: photo, Host: r.HostName, Department: r.Department,
		Purpose: r.Purpose, Identity: r.IdentityReviewStatus, Start: r.ScheduledStart, End: r.ScheduledEnd, ValidFrom: r.ValidFrom, ValidUntil: r.ValidUntil,
		InAt: r.CheckedInAt, Watch: restriction == visitor.Watch,
	}
	return out, nil
}

func (s *Service) photo(ctx context.Context, key *string) (*string, error) {
	if key == nil {
		return nil, nil
	}
	link, err := s.Store.PresignDownload(ctx, *key, "image/jpeg", photoLink)
	if err != nil {
		return nil, err
	}
	return &link, nil
}

func (s *Service) handleValidate(w http.ResponseWriter, r *http.Request) error {
	var in scan
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := s.validate(r.Context(), rbac.FromContext(r.Context()), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type passageView struct {
	VisitID   uuid.UUID `json:"visit_id"`
	FullName  string    `json:"full_name"`
	Direction string    `json:"direction"`
	At        time.Time `json:"at"`
}

func write(w http.ResponseWriter, out *result, err error) error {
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, passageView{VisitID: out.VisitID, FullName: out.FullName, Direction: out.Direction, At: out.At})
	return nil
}

func (s *Service) authorizeHandler(direction string, permission rbac.Permission) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			GateID uuid.UUID `json:"gate_id"`
			Token  string    `json:"qr_token"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.authorize(r.Context(), rbac.FromContext(r.Context()), permission, passage{
			scan: scan{GateID: in.GateID, Direction: direction, Token: in.Token}, key: r.Header.Get("Idempotency-Key"),
		})
		return write(w, out, err)
	}
}

func (s *Service) handleException(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		GateID    uuid.UUID `json:"gate_id"`
		Direction string    `json:"direction"`
		Number    string    `json:"pass_number"`
		VisitID   uuid.UUID `json:"visit_id"`
		Reason    string    `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := s.exception(r.Context(), rbac.FromContext(r.Context()), passage{
		scan: scan{GateID: in.GateID, Direction: in.Direction, Number: in.Number}, visitID: in.VisitID, key: r.Header.Get("Idempotency-Key"),
	}, in.Reason)
	return write(w, out, err)
}

type insideView struct {
	VisitID      uuid.UUID `json:"visit_id"`
	BookingID    uuid.UUID `json:"booking_id"`
	PassNumber   string    `json:"pass_number"`
	FullName     string    `json:"full_name"`
	Organization *string   `json:"organization"`
	PhotoURL     *string   `json:"photo_url"`
	Host         string    `json:"meeting_person"`
	Department   *string   `json:"department"`
	Purpose      string    `json:"purpose"`
	InAt         time.Time `json:"checked_in_at"`
	GateName     string    `json:"gate_name"`
	LocationID   uuid.UUID `json:"location_id"`
	LocationName string    `json:"location_name"`
	Timezone     string    `json:"timezone"`
	End          time.Time `json:"scheduled_end"`
	// Overdue means that the time of the pass is over, and nobody has seen them leave.
	Overdue bool `json:"overdue"`
}

func (s *Service) listInside(ctx context.Context, q *db.Queries, params db.ListInsideParams) ([]insideView, error) {
	params.Now = s.Now()
	rows, err := q.ListInside(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list visitors inside: %w", err)
	}
	out := make([]insideView, len(rows))
	for i, row := range rows {
		photo, err := s.photo(ctx, row.PhotoKey)
		if err != nil {
			return nil, err
		}
		out[i] = insideView{
			VisitID: row.ID, BookingID: row.BookingID, PassNumber: row.PassNumber, FullName: row.FullName, Organization: row.Organization, PhotoURL: photo,
			Host: row.HostName, Department: row.Department, Purpose: row.Purpose, InAt: row.CheckedInAt, GateName: row.GateName, LocationID: row.LocationID,
			LocationName: row.LocationName, Timezone: row.Timezone, End: row.ScheduledEnd, Overdue: row.Overdue,
		}
	}
	return out, nil
}

// idFilter reads an optional ID from the query.
func idFilter(r *http.Request, name string) (*uuid.UUID, error) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return nil, nil
	}
	id, err := uuid.Parse(text)
	if err != nil {
		return nil, apperr.Problems{name: "This is not a valid ID."}.Err()
	}
	return &id, nil
}

func (s *Service) writeInside(w http.ResponseWriter, r *http.Request, params db.ListInsideParams) error {
	var err error
	if params.LocationID, err = idFilter(r, "location_id"); err != nil {
		return err
	}
	out := struct {
		Items []insideView `json:"items"`
	}{}
	err = s.DB.InTenant(r.Context(), params.TenantID, func(q *db.Queries) (err error) {
		out.Items, err = s.listInside(r.Context(), q, params)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) inside(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.GateEventRead) {
		return apperr.Forbidden
	}
	where := p.Grants.Around(rbac.GateEventRead)
	return s.writeInside(w, r, db.ListInsideParams{TenantID: p.TenantID, Everywhere: where.Everywhere, InLocations: where.Locations, InCompanies: where.Companies})
}

// ownInside lists the visitors of the signed-in employee.
func (s *Service) ownInside(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.BookingReadOwn) {
		return apperr.Forbidden
	}
	// An account without an employee has no visitors, and the zero ID finds none.
	id := uuid.Nil
	if p.EmployeeID != nil {
		id = *p.EmployeeID
	}
	return s.writeInside(w, r, db.ListInsideParams{TenantID: p.TenantID, Everywhere: true, EmployeeID: &id})
}

// opened keeps one audit entry for each time that somebody looks at the register, although
// the page asks again every few seconds.
var opened = ratelimit.Rule{Name: "register-opened", Limit: 1, Window: 15 * time.Minute}

type placeView struct {
	ID       uuid.UUID    `json:"id"`
	Name     string       `json:"name"`
	Timezone string       `json:"timezone"`
	People   []insideView `json:"people"`
}

// register is the evacuation register: everybody inside, by location. A location where
// nobody is inside is listed too, so that an empty list cannot be mistaken for a fault.
func (s *Service) register(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.EmergencyRead) {
		return apperr.Forbidden
	}
	location, err := idFilter(r, "location_id")
	if err != nil {
		return err
	}
	where := p.Grants.Around(rbac.EmergencyRead)
	out := struct {
		At        time.Time   `json:"generated_at"`
		Locations []placeView `json:"locations"`
	}{At: s.Now(), Locations: []placeView{}}
	first := s.Limiter.Check(r.Context(), opened, p.SessionID.String()) == nil
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		places, err := q.ListPlaces(r.Context(), db.ListPlacesParams{
			TenantID: p.TenantID, Everywhere: where.Everywhere, InLocations: where.Locations, InCompanies: where.Companies, LocationID: location,
		})
		if err != nil {
			return fmt.Errorf("list locations: %w", err)
		}
		people, err := s.listInside(r.Context(), q, db.ListInsideParams{
			TenantID: p.TenantID, Everywhere: where.Everywhere, InLocations: where.Locations, InCompanies: where.Companies, LocationID: location,
		})
		if err != nil {
			return err
		}
		for _, place := range places {
			v := placeView{ID: place.ID, Name: place.Name, Timezone: place.Timezone, People: []insideView{}}
			for _, someone := range people {
				if someone.LocationID == place.ID {
					v.People = append(v.People, someone)
				}
			}
			out.Locations = append(out.Locations, v)
		}
		if !first {
			return nil
		}
		return audit.Record(r.Context(), q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "emergency.register_opened", ResourceType: "tenant", ResourceID: p.TenantID,
			After: map[string]any{"location_id": location, "people": len(people)},
		})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type eventView struct {
	ID           uuid.UUID  `json:"id"`
	Type         string     `json:"event_type"`
	Direction    string     `json:"direction"`
	Code         string     `json:"reason_code"`
	Message      *string    `json:"message"`
	Reason       *string    `json:"reason"`
	At           time.Time  `json:"at"`
	GateName     string     `json:"gate_name"`
	LocationName string     `json:"location_name"`
	Timezone     string     `json:"timezone"`
	Operator     string     `json:"operator"`
	Device       *string    `json:"device"`
	BookingID    *uuid.UUID `json:"booking_id"`
	PassNumber   *string    `json:"pass_number"`
	FullName     *string    `json:"full_name"`
}

func (s *Service) events(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.GateEventRead) {
		return apperr.Forbidden
	}
	where, query := p.Grants.Reach(rbac.GateEventRead), r.URL.Query()
	params := db.ListGateEventsParams{
		TenantID: p.TenantID, Everywhere: where.Everywhere, InLocations: where.Locations, InCompanies: where.Companies, InGates: where.Gates,
		EventType: query.Get("type"), PageSize: pageSize + 1,
	}
	if params.EventType != "" && !slices.Contains([]string{"entry", "exit", "denied", "manual_exception"}, params.EventType) {
		return apperr.Problems{"type": "Unknown type."}.Err()
	}
	var err error
	if params.GateID, err = idFilter(r, "gate_id"); err != nil {
		return err
	}
	if params.BeforeTime, params.BeforeID, err = httpx.DecodeTimeCursor(query.Get("cursor")); err != nil {
		return err
	}
	page := httpx.Page[eventView]{Items: []eventView{}}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListGateEvents(r.Context(), params)
		if err != nil {
			return fmt.Errorf("list gate events: %w", err)
		}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[pageSize-1]
			page.NextCursor = httpx.EncodeCursor(last.OccurredAt.Format(time.RFC3339Nano), last.ID.String())
		}
		for _, row := range rows {
			v := eventView{
				ID: row.ID, Type: row.EventType, Direction: row.Direction, Code: row.DecisionCode, Reason: row.Reason, At: row.OccurredAt,
				GateName: row.GateName, LocationName: row.LocationName, Timezone: row.Timezone, Operator: row.Operator, Device: row.DeviceName,
				BookingID: row.BookingID, PassNumber: row.PassNumber, FullName: row.FullName,
			}
			if message, refused := messages[Code(row.DecisionCode)]; refused {
				v.Message = &message
			}
			page.Items = append(page.Items, v)
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

// compared is a number of the last 4 weeks, and that of the 4 weeks before if GatePass was in use then.
type compared struct {
	Recent int64  `json:"recent"`
	Before *int64 `json:"before"`
}

func (s *Service) comparison(w http.ResponseWriter, r *http.Request) error {
	const period = 4 * 7 * 24 * time.Hour
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.BookingRead) {
		return apperr.Forbidden
	}
	location, err := idFilter(r, "location_id")
	if err != nil {
		return err
	}
	where, now := p.Grants.Reach(rbac.BookingRead), s.Now()
	var row db.CompareWeeksRow
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		row, err = q.CompareWeeks(r.Context(), db.CompareWeeksParams{
			TenantID: p.TenantID, Everywhere: where.Everywhere, InLocations: where.Locations, InCompanies: where.Companies, LocationID: location,
			Since: now.Add(-2 * period), Middle: now.Add(-period), Now: now,
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("compare weeks: %w", err)
	}
	with := func(recent, before int64) compared {
		if !row.Comparable {
			return compared{Recent: recent}
		}
		return compared{Recent: recent, Before: &before}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]compared{
		"expected": with(row.Expected, row.ExpectedBefore), "requests": with(row.Requests, row.RequestsBefore), "entries": with(row.Entries, row.EntriesBefore),
	})
	return nil
}

func (s *Service) dashboard(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.BookingRead) {
		return apperr.Forbidden
	}
	location, err := idFilter(r, "location_id")
	if err != nil {
		return err
	}
	where := p.Grants.Reach(rbac.BookingRead)
	var out struct {
		Expected   int64 `json:"expected"`
		Identity   int64 `json:"identity_open"`
		Unanswered int64 `json:"unanswered"`
		Inside     int64 `json:"inside"`
		Overdue    int64 `json:"overdue"`
	}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		row, err := q.CountToday(r.Context(), db.CountTodayParams{
			TenantID: p.TenantID, Everywhere: where.Everywhere, InLocations: where.Locations, InCompanies: where.Companies, LocationID: location, Now: s.Now(),
		})
		out.Expected, out.Identity, out.Unanswered, out.Inside, out.Overdue = row.Expected, row.IdentityOpen, row.Unanswered, row.Inside, row.Overdue
		return err
	})
	if err != nil {
		return fmt.Errorf("count today: %w", err)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}
