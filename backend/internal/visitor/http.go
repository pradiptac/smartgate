package visitor

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/reception/visitors", httpx.Handler(s.list))
	r.Method(http.MethodPost, "/reception/visitors", httpx.Handler(s.handleCreate))
	r.Method(http.MethodPost, "/reception/visitors/matches", httpx.Handler(s.matches))
	r.Method(http.MethodGet, "/reception/visitors/{id}", httpx.Handler(s.get))
	r.Method(http.MethodPut, "/reception/visitors/{id}", httpx.Handler(s.handleUpdate))
	r.Method(http.MethodPut, "/reception/visitors/{id}/photo", httpx.Handler(s.handlePhoto))
	r.Method(http.MethodPost, "/reception/visitors/{id}/contacts/{type}/verify", httpx.Handler(s.handleVerify))
	r.Method(http.MethodGet, "/reception/visitor-policy", httpx.Handler(s.getPolicy))
	r.Method(http.MethodPut, "/admin/visitor-policy", httpx.Handler(s.handlePolicy))
	r.Method(http.MethodGet, "/admin/restrictions", httpx.Handler(s.restrictions))
	r.Method(http.MethodPost, "/admin/restrictions", httpx.Handler(s.handleRestrict))
	r.Method(http.MethodPost, "/admin/restrictions/{id}/lift", httpx.Handler(s.handleLift))
}

type contactView struct {
	Value      string     `json:"value"`
	VerifiedAt *time.Time `json:"verified_at"`
}

type view struct {
	ID           uuid.UUID    `json:"id"`
	FullName     string       `json:"full_name"`
	Organization *string      `json:"organization"`
	LocationID   *uuid.UUID   `json:"location_id"`
	LocationName *string      `json:"location_name"`
	Mobile       *contactView `json:"mobile"`
	Email        *contactView `json:"email"`
	PhotoURL     *string      `json:"photo_url"`
	// Restriction is what the restriction list says, without the reason.
	Restriction *string   `json:"restriction"`
	CreatedAt   time.Time `json:"created_at"`
}

// mask leaves enough of a contact to recognize it, and too little to use it.
func mask(c known) string {
	if c.kind == contact.Email {
		name, domain, _ := strings.Cut(c.value, "@")
		first := []rune(name)[:1]
		return string(first) + "•••@" + domain
	}
	return "••••••" + c.value[max(0, len(c.value)-4):]
}

// views shows visitors. Contacts are masked unless full says otherwise.
func (s *Service) views(r *http.Request, q *db.Queries, p *rbac.Principal, full bool, rows []db.ListVisitorsRow) ([]view, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	contacts, err := s.contactsOf(r.Context(), q, p.TenantID, ids...)
	if err != nil {
		return nil, err
	}
	views := make([]view, len(rows))
	for i, row := range rows {
		v := view{
			ID: row.ID, FullName: row.FullName, Organization: row.Organization, LocationID: row.LocationID,
			LocationName: row.LocationName, CreatedAt: row.CreatedAt,
		}
		if row.Restriction != "" {
			v.Restriction = &row.Restriction
		}
		for _, c := range contacts[row.ID] {
			shown := &contactView{Value: mask(c), VerifiedAt: c.verified}
			if full {
				shown.Value = c.value
			}
			if c.kind == contact.Mobile {
				v.Mobile = shown
			} else {
				v.Email = shown
			}
		}
		if row.PhotoKey != nil {
			link, err := s.Store.PresignDownload(r.Context(), *row.PhotoKey, jpegType, photoLink)
			if err != nil {
				return nil, err
			}
			v.PhotoURL = &link
		}
		views[i] = v
	}
	return views, nil
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.VisitorRead) {
		return apperr.Forbidden
	}
	reach := p.Grants.Reach(rbac.VisitorRead)
	params := db.ListVisitorsParams{
		TenantID: p.TenantID, Now: s.Now(), PageSize: pageSize + 1, Everywhere: reach.Everywhere, InLocations: reach.Locations, InCompanies: reach.Companies,
	}
	// A whole number or address finds its owner. Part of one cannot, because only a hash
	// of it is searchable.
	params.Search = strings.Join(strings.Fields(r.URL.Query().Get("search")), " ")
	if kind, value, ok := contact.Guess(params.Search, s.Region); ok {
		params.Search, params.ContactHmac = "", s.Contacts.Lookup(p.TenantID, kind, value)
	}
	var err error
	if params.AfterName, params.AfterID, err = httpx.DecodeCursor(r.URL.Query().Get("cursor")); err != nil {
		return err
	}
	page := httpx.Page[view]{}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListVisitors(r.Context(), params)
		if err != nil {
			return fmt.Errorf("list visitors: %w", err)
		}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[pageSize-1]
			page.NextCursor = httpx.EncodeCursor(last.FullName, last.ID.String())
		}
		page.Items, err = s.views(r, q, p, false, rows)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.VisitorRead) {
		return apperr.Forbidden
	}
	var views []view
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		row, err := s.find(r.Context(), q, p, rbac.VisitorRead, id)
		if err != nil {
			return err
		}
		// Only those who work with the visitor need to reach them.
		_, err = s.find(r.Context(), q, p, rbac.VisitorUpdate, id)
		if err != nil && !errors.Is(err, apperr.NotFound) {
			return err
		}
		views, err = s.views(r, q, p, err == nil, []db.ListVisitorsRow{row})
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, views[0])
	return nil
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Details
		LocationID *uuid.UUID `json:"location_id"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	id, err := s.create(r.Context(), rbac.FromContext(r.Context()), in.Details, in.LocationID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
	return nil
}

type match struct {
	Visitor view     `json:"visitor"`
	Same    []string `json:"same"`
}

// matches suggests visitors who may already be registered. It changes nothing: two people
// can share a name, a family phone or an office address, so a person has to decide.
func (s *Service) matches(w http.ResponseWriter, r *http.Request) error {
	var in Details
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.VisitorRead) {
		return apperr.Forbidden
	}
	problems := apperr.Problems{}
	contacts := s.clean(problems, p.TenantID, &in)
	if err := problems.Err(); err != nil {
		return err
	}
	reach := p.Grants.Reach(rbac.VisitorRead)
	params := db.MatchVisitorsParams{
		TenantID: p.TenantID, FullName: in.FullName, PageSize: matchSize, Everywhere: reach.Everywhere, InLocations: reach.Locations, InCompanies: reach.Companies,
	}
	for _, c := range contacts {
		if c.kind == contact.Mobile {
			params.MobileHmac = c.hash
		} else {
			params.EmailHmac = c.hash
		}
	}
	items := []match{}
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		found, err := q.MatchVisitors(r.Context(), params)
		if err != nil {
			return fmt.Errorf("match visitors: %w", err)
		}
		for _, m := range found {
			row, err := s.find(r.Context(), q, p, rbac.VisitorRead, m.ID)
			if err != nil {
				return err
			}
			shown, err := s.views(r, q, p, false, []db.ListVisitorsRow{row})
			if err != nil {
				return err
			}
			item := match{Visitor: shown[0], Same: []string{}}
			for _, field := range []struct {
				name string
				same bool
			}{{"mobile", m.SameMobile}, {"email", m.SameEmail}, {"full_name", m.SameName}} {
				if field.same {
					item.Same = append(item.Same, field.name)
				}
			}
			items = append(items, item)
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]match{"items": items})
	return nil
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in Details
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.update(r.Context(), rbac.FromContext(r.Context()), id, in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handlePhoto(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != jpegType {
		return apperr.New(http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Send a JPEG photo.")
	}
	file, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPhotoBytes))
	if errors.As(err, new(*http.MaxBytesError)) {
		return apperr.New(http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "The photo is larger than 2 MB.")
	}
	if err != nil {
		return fmt.Errorf("read photo: %w", err)
	}
	if err := s.setPhoto(r.Context(), rbac.FromContext(r.Context()), id, file); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleVerify(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Token string `json:"verification_token"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.verify(r.Context(), rbac.FromContext(r.Context()), id, contact.Type(chi.URLParam(r, "type")), in.Token); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) getPolicy(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.VisitorRead) {
		return apperr.Forbidden
	}
	var out policy
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		row, err := q.GetVisitorPolicy(r.Context(), p.TenantID)
		out = policy(row)
		return err
	})
	if err != nil {
		return fmt.Errorf("read policy: %w", err)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) handlePolicy(w http.ResponseWriter, r *http.Request) error {
	var in policy
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.setPolicy(r.Context(), rbac.FromContext(r.Context()), in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
