// Package organization manages the units of a customer: companies, locations, buildings,
// floors, departments and gates, and the types of visit that it takes.
package organization

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/tenant"
)

// The states of a unit. A unit is never deleted, because past visits refer to it.
const (
	active   = "active"
	inactive = "inactive"
)

// Service manages the units.
type Service struct {
	DB      *database.DB
	Tenants *tenant.Service
	Now     func() time.Time
}

// fields is what a client can set on one kind of unit.
type fields interface {
	// validate normalizes the values and records what is wrong with them.
	validate(apperr.Problems)
	// parent is the unit that this one belongs to.
	parent() uuid.UUID
	status() *string
	insert(ctx context.Context, q *db.Queries, tenantID uuid.UUID) (uuid.UUID, error)
	update(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) error
}

// unit is a stored unit.
type unit struct {
	id     uuid.UUID
	fields fields
	// at is the unit itself together with the units that contain it.
	at rbac.Resource
}

// MarshalJSON puts the ID in front of the fields.
func (u unit) MarshalJSON() ([]byte, error) {
	body, err := json.Marshal(u.fields)
	if err != nil {
		return nil, err
	}
	return append([]byte(`{"id":"`+u.id.String()+`",`), body[1:]...), nil
}

// kind describes one kind of unit.
type kind struct {
	name string
	path string
	// manage is what somebody needs to add or change one.
	manage rbac.Permission
	// parent is nil for what belongs to the tenant itself.
	parent      *kind
	parentField string
	empty       func() fields
	// list reads all units, or the one with the given ID.
	list func(ctx context.Context, q *db.Queries, tenantID uuid.UUID, id *uuid.UUID) ([]unit, error)
	// inUse reports whether something active depends on the unit. inUseMessage says what to do then.
	inUse        func(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (bool, error)
	inUseMessage string
	// limited is what a plan limits, if it limits this kind.
	limited entitlement.Key
}

// within makes a change if the plan of the tenant has room for it.
func (s *Service) within(ctx context.Context, q *db.Queries, tenantID uuid.UUID, k *kind, change func() error) error {
	if k.limited == "" {
		return change()
	}
	return entitlement.Within(ctx, q, tenantID, s.Now(), change, k.limited)
}

// words is the name as people read it.
func (k *kind) words() string { return strings.ReplaceAll(k.name, "_", " ") }

func (k *kind) get(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (unit, bool, error) {
	units, err := k.list(ctx, q, tenantID, &id)
	if err != nil {
		return unit{}, false, fmt.Errorf("find %s: %w", k.name, err)
	}
	if len(units) == 0 {
		return unit{}, false, nil
	}
	return units[0], true, nil
}

// checkParent returns where the parent is. Active units need an active parent.
func (k *kind) checkParent(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (rbac.Resource, error) {
	if k.parent == nil {
		return rbac.Resource{}, nil
	}
	parent, found, err := k.parent.get(ctx, q, tenantID, id)
	if err != nil {
		return rbac.Resource{}, err
	}
	if !found {
		return rbac.Resource{}, apperr.Problems{k.parentField: "The " + k.parent.name + " was not found."}.Err()
	}
	if *parent.fields.status() != active {
		return parent.at, apperr.Problems{k.parentField: "The " + k.parent.name + " is inactive. Activate it first."}.Err()
	}
	return parent.at, nil
}

func (s *Service) create(ctx context.Context, p *rbac.Principal, k *kind, in fields) (id uuid.UUID, err error) {
	if err := validate(in); err != nil {
		return uuid.Nil, err
	}
	if *in.status() != active {
		return uuid.Nil, apperr.Problems{"status": "A new " + k.words() + " starts active."}.Err()
	}
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		if err := q.LockOrganization(ctx, p.TenantID); err != nil {
			return fmt.Errorf("lock organization: %w", err)
		}
		at, parentErr := k.checkParent(ctx, q, p.TenantID, in.parent())
		if err := p.Require(k.manage, at); err != nil {
			return err
		}
		if parentErr != nil {
			return parentErr
		}
		if err := s.within(ctx, q, p.TenantID, k, func() error {
			if id, err = in.insert(ctx, q, p.TenantID); err != nil {
				return taken(err, k)
			}
			return nil
		}); err != nil {
			return err
		}
		return s.record(ctx, q, p, k, k.name+".created", id, nil, in)
	})
	return id, err
}

func (s *Service) update(ctx context.Context, p *rbac.Principal, k *kind, id uuid.UUID, in fields) error {
	if err := validate(in); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		if err := q.LockOrganization(ctx, p.TenantID); err != nil {
			return fmt.Errorf("lock organization: %w", err)
		}
		before, found, err := k.get(ctx, q, p.TenantID, id)
		if err != nil {
			return err
		}
		if !found {
			return apperr.NotFound
		}
		if err := p.Require(k.manage, before.at); err != nil {
			return err
		}
		if in.parent() != before.fields.parent() {
			return apperr.Problems{k.parentField: "A " + k.name + " cannot be moved. Create a new one instead."}.Err()
		}
		action := k.name + ".updated"
		switch from, to := *before.fields.status(), *in.status(); {
		case from == active && to == inactive:
			action = k.name + ".deactivated"
			used, err := k.inUse(ctx, q, p.TenantID, id)
			if err != nil {
				return fmt.Errorf("check use of %s: %w", k.name, err)
			}
			if used {
				return apperr.Conflict("IN_USE", k.inUseMessage)
			}
		case from == inactive && to == active:
			action = k.name + ".activated"
			if _, err := k.checkParent(ctx, q, p.TenantID, in.parent()); err != nil {
				return err
			}
		}
		if err := s.within(ctx, q, p.TenantID, k, func() error {
			if err := in.update(ctx, q, p.TenantID, id); err != nil {
				return taken(err, k)
			}
			return nil
		}); err != nil {
			return err
		}
		return s.record(ctx, q, p, k, action, id, before.fields, in)
	})
}

func validate(in fields) error {
	if *in.status() == "" {
		*in.status() = active
	}
	problems := apperr.Problems{}
	problems.Check(*in.status() == active || *in.status() == inactive, "status", "Unknown status.")
	in.validate(problems)
	return problems.Err()
}

// taken explains a name or code that is already in use.
func taken(err error, k *kind) error {
	for index, field := range map[string]string{
		"companies_name_idx": "name", "locations_name_idx": "name", "locations_code_idx": "code",
		"buildings_name_idx": "name", "floors_name_idx": "name", "departments_name_idx": "name",
		"gates_name_idx": "name", "visitor_categories_name_idx": "name",
	} {
		if database.IsUniqueViolation(err, index) {
			return apperr.Problems{field: "Another " + k.words() + " already uses this " + field + "."}.Err()
		}
	}
	return fmt.Errorf("save %s: %w", k.name, err)
}

func (s *Service) record(ctx context.Context, q *db.Queries, p *rbac.Principal, k *kind, action string, id uuid.UUID, before, after any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: p.TenantID, UserID: p.UserID, Action: action, ResourceType: k.name, ResourceID: id, Before: before, After: after,
	})
}

// PublicRoutes serves visitors.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Method(http.MethodGet, "/public/{tenantSlug}/locations", httpx.Handler(s.publicLocations))
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	for _, k := range []*kind{companies, locations, buildings, floors, departments, gates, categories} {
		r.Method(http.MethodGet, k.path, s.handleList(k))
		r.Method(http.MethodPost, k.path, s.handleCreate(k))
		r.Method(http.MethodPut, k.path+"/{id}", s.handleUpdate(k))
	}
}

func (s *Service) handleList(k *kind) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		p := rbac.FromContext(r.Context())
		if !p.Grants.CanSomewhere(rbac.OrganizationRead) {
			return apperr.Forbidden
		}
		page := httpx.Page[unit]{Items: []unit{}}
		err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
			units, err := k.list(r.Context(), q, p.TenantID, nil)
			if err != nil {
				return fmt.Errorf("list %s: %w", k.name, err)
			}
			for _, u := range units {
				// What lies nowhere concerns everybody.
				if u.at == (rbac.Resource{}) || p.Grants.CanWithin(rbac.OrganizationRead, u.at) {
					page.Items = append(page.Items, u)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, http.StatusOK, page)
		return nil
	}
}

func (s *Service) handleCreate(k *kind) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		in := k.empty()
		if err := httpx.DecodeJSON(w, r, in); err != nil {
			return err
		}
		id, err := s.create(r.Context(), rbac.FromContext(r.Context()), k, in)
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
		return nil
	}
}

func (s *Service) handleUpdate(k *kind) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		in := k.empty()
		if err := httpx.DecodeJSON(w, r, in); err != nil {
			return err
		}
		if err := s.update(r.Context(), rbac.FromContext(r.Context()), k, id, in); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

type publicLocation struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Timezone string    `json:"timezone"`
	Address  *address  `json:"address"`
}

func (s *Service) publicLocations(w http.ResponseWriter, r *http.Request) error {
	t, err := s.Tenants.Public(r)
	if err != nil {
		return err
	}
	page := httpx.Page[publicLocation]{Items: []publicLocation{}}
	err = s.DB.InTenant(r.Context(), t.ID, func(q *db.Queries) error {
		rows, err := q.ListPublicLocations(r.Context(), t.ID)
		if err != nil {
			return fmt.Errorf("list locations: %w", err)
		}
		for _, row := range rows {
			at, err := decodeAddress(row.Address)
			if err != nil {
				return err
			}
			page.Items = append(page.Items, publicLocation{ID: row.ID, Name: row.Name, Timezone: row.Timezone, Address: at})
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}
