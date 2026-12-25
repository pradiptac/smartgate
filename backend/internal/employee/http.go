package employee

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const (
	pageSize = 50
	// directorySize and minDirectorySearch keep visitors from copying the directory.
	directorySize      = 10
	minDirectorySearch = 3
)

var directoryIP = ratelimit.Rule{Name: "directory-ip", Limit: 120, Window: 10 * time.Minute}

// PublicRoutes serves visitors.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Method(http.MethodGet, "/public/{tenantSlug}/employees", httpx.Handler(s.directory))
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/employee/me", httpx.Handler(s.me))
	r.Method(http.MethodGet, "/admin/employees", httpx.Handler(s.list))
	r.Method(http.MethodPost, "/admin/employees", httpx.Handler(s.handleCreate))
	r.Method(http.MethodPost, "/admin/employees/import", httpx.Handler(s.handleImport))
	r.Method(http.MethodGet, "/admin/employees/{id}", httpx.Handler(s.get))
	r.Method(http.MethodPut, "/admin/employees/{id}", httpx.Handler(s.handleUpdate))
	r.Method(http.MethodPut, "/admin/employees/{id}/status", httpx.Handler(s.handleStatus))
	r.Method(http.MethodPost, "/admin/employees/{id}/invite", httpx.Handler(s.handleInvite))
}

type view struct {
	ID uuid.UUID `json:"id"`
	details
	CompanyName    string    `json:"company_name"`
	DepartmentName *string   `json:"department_name"`
	Status         string    `json:"status"`
	Account        *account  `json:"account"`
	CreatedAt      time.Time `json:"created_at"`
}

type account struct {
	UserID uuid.UUID `json:"user_id"`
	Status string    `json:"status"`
}

func viewOf(row db.ListEmployeesRow) view {
	v := view{
		ID: row.ID, details: detailsOf(row), CompanyName: row.CompanyName, DepartmentName: row.DepartmentName,
		Status: row.Status, CreatedAt: row.CreatedAt,
	}
	if row.UserID != nil {
		v.Account = &account{UserID: *row.UserID, Status: *row.UserStatus}
	}
	return v
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.EmployeeRead) {
		return apperr.Forbidden
	}
	query := r.URL.Query()
	reach := p.Grants.Reach(rbac.EmployeeRead)
	params := db.ListEmployeesParams{
		TenantID: p.TenantID, Search: strings.TrimSpace(query.Get("search")), PageSize: pageSize + 1,
		AllEmployees: reach.Everywhere, InCompanies: reach.Companies, InLocations: reach.Locations, InDepartments: reach.Departments,
	}
	if status := query.Get("status"); status != "" {
		params.Status = &status
	}
	for name, into := range map[string]**uuid.UUID{
		"company_id": &params.CompanyID, "department_id": &params.DepartmentID, "location_id": &params.LocationID,
	} {
		if err := queryID(r, name, into); err != nil {
			return err
		}
	}
	var err error
	if params.AfterName, params.AfterID, err = httpx.DecodeCursor(query.Get("cursor")); err != nil {
		return err
	}
	page := httpx.Page[view]{Items: []view{}}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListEmployees(r.Context(), params)
		if err != nil {
			return fmt.Errorf("list employees: %w", err)
		}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[pageSize-1]
			page.NextCursor = httpx.EncodeCursor(last.FullName, last.ID.String())
		}
		for _, row := range rows {
			page.Items = append(page.Items, viewOf(row))
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func queryID(r *http.Request, name string, into **uuid.UUID) error {
	text := r.URL.Query().Get(name)
	if text == "" {
		return nil
	}
	id, err := uuid.Parse(text)
	if err != nil {
		return apperr.Problems{name: "This is not a valid ID."}.Err()
	}
	*into = &id
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := rbac.FromContext(r.Context())
	return s.show(w, r, id, p.Grants.Reach(rbac.EmployeeRead))
}

// me shows the signed-in person's own profile, which needs no permission.
func (s *Service) me(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if p.EmployeeID == nil {
		return apperr.NotFound
	}
	return s.show(w, r, *p.EmployeeID, rbac.Reach{Everywhere: true})
}

func (s *Service) show(w http.ResponseWriter, r *http.Request, id uuid.UUID, reach rbac.Reach) error {
	p := rbac.FromContext(r.Context())
	var rows []db.ListEmployeesRow
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		rows, err = q.ListEmployees(r.Context(), db.ListEmployeesParams{
			TenantID: p.TenantID, ID: &id, PageSize: 1,
			AllEmployees: reach.Everywhere, InCompanies: reach.Companies, InLocations: reach.Locations, InDepartments: reach.Departments,
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("find employee: %w", err)
	}
	if len(rows) == 0 {
		return apperr.NotFound
	}
	httpx.WriteJSON(w, http.StatusOK, viewOf(rows[0]))
	return nil
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		details
		Invite bool `json:"invite"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	id, err := s.create(r.Context(), rbac.FromContext(r.Context()), in.details, in.Invite)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
	return nil
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	var in details
	return s.change(w, r, &in, func(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
		return s.update(ctx, p, id, in)
	})
}

func (s *Service) handleStatus(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Status string `json:"status"`
	}
	return s.change(w, r, &in, func(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
		return s.setStatus(ctx, p, id, in.Status)
	})
}

func (s *Service) handleInvite(w http.ResponseWriter, r *http.Request) error {
	return s.change(w, r, nil, s.inviteAgain)
}

// change reads a body, if there is one, and runs an action on the employee in the path.
func (s *Service) change(w http.ResponseWriter, r *http.Request, body any, run func(context.Context, *rbac.Principal, uuid.UUID) error) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if body != nil {
		if err := httpx.DecodeJSON(w, r, body); err != nil {
			return err
		}
	}
	if err := run(r.Context(), rbac.FromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleImport(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.EmployeeCreate) {
		return apperr.Forbidden
	}
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != "text/csv" {
		return apperr.New(http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Send a CSV file.")
	}
	file, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImportBytes))
	if errors.As(err, new(*http.MaxBytesError)) {
		return apperr.New(http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "The file is larger than 1 MB. Split it into smaller files.")
	}
	if err != nil {
		return fmt.Errorf("read import: %w", err)
	}
	query := r.URL.Query()
	report, err := s.load(r.Context(), p, file, query.Get("check") == "true", query.Get("invite") == "true")
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, report)
	return nil
}

type meetingPerson struct {
	ID             uuid.UUID `json:"id"`
	FullName       string    `json:"full_name"`
	Designation    *string   `json:"designation"`
	DepartmentName *string   `json:"department_name"`
}

// directory lets a visitor find the person they came to meet, once they know the name.
func (s *Service) directory(w http.ResponseWriter, r *http.Request) error {
	t, err := s.Tenants.Public(r)
	if err != nil {
		return err
	}
	if err := s.Limiter.Check(r.Context(), directoryIP, audit.RequestFrom(r.Context()).IP.String()); err != nil {
		return err
	}
	search := strings.Join(strings.Fields(r.URL.Query().Get("search")), " ")
	if utf8.RuneCountInString(search) < minDirectorySearch {
		return apperr.Problems{"search": fmt.Sprintf("Enter at least %d letters of the name.", minDirectorySearch)}.Err()
	}
	var locationID *uuid.UUID
	if err := queryID(r, "location_id", &locationID); err != nil {
		return err
	}
	var body struct {
		Items []meetingPerson `json:"items"`
		More  bool            `json:"more"`
	}
	body.Items = []meetingPerson{}
	err = s.DB.InTenant(r.Context(), t.ID, func(q *db.Queries) error {
		config, err := q.GetPublicTenantConfig(r.Context(), t.ID)
		if err != nil {
			return fmt.Errorf("read config: %w", err)
		}
		if !config.PublicBookingEnabled {
			return apperr.New(http.StatusForbidden, "BOOKING_DISABLED", "This organization does not take bookings online. Ask at reception.")
		}
		rows, err := q.SearchMeetingPersons(r.Context(), db.SearchMeetingPersonsParams{
			TenantID: t.ID, Search: search, LocationID: locationID, PageSize: directorySize + 1,
		})
		if err != nil {
			return fmt.Errorf("search directory: %w", err)
		}
		if len(rows) > directorySize {
			rows, body.More = rows[:directorySize], true
		}
		for _, row := range rows {
			body.Items = append(body.Items, meetingPerson(row))
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, body)
	return nil
}
