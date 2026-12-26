// Package role manages a tenant's roles.
package role

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

var (
	errSystem = apperr.Conflict("SYSTEM_ROLE", "Built-in roles cannot be changed. Create a new role instead.")
	errInUse  = apperr.Conflict("ROLE_IN_USE", "This role is still assigned to users. Remove it from them first.")
	errBeyond = apperr.New(http.StatusForbidden, "EXCEEDS_OWN_PERMISSIONS", "You can only give permissions that you hold yourself.")
)

// Service manages roles.
type Service struct {
	DB  *database.DB
	Now func() time.Time
}

type input struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	RequiresMFA bool              `json:"requires_mfa"`
	Permissions []rbac.Permission `json:"permissions"`
}

func (in *input) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	slices.Sort(in.Permissions)
	in.Permissions = slices.Compact(in.Permissions)
	problems := apperr.Problems{}
	problems.Check(in.Name != "" && utf8.RuneCountInString(in.Name) <= 80, "name", "Enter a name of up to 80 characters.")
	problems.Check(utf8.RuneCountInString(in.Description) <= 500, "description", "Use up to 500 characters.")
	problems.Check(len(in.Permissions) > 0, "permissions", "Choose at least one permission.")
	for _, p := range in.Permissions {
		problems.Check(slices.Contains(rbac.All, p), "permissions", "One of the permissions does not exist.")
	}
	return problems.Err()
}

func (in *input) texts() []string {
	texts := make([]string, len(in.Permissions))
	for i, p := range in.Permissions {
		texts[i] = string(p)
	}
	return texts
}

// covered reports whether the actor may hand out these permissions. A role can be
// assigned tenant-wide, so the actor must hold them tenant-wide.
func covered(p *rbac.Principal, permissions []rbac.Permission) bool {
	return p.Grants.Covers(rbac.Grants{{TenantWide: true, Permissions: permissions}})
}

func (s *Service) create(ctx context.Context, p *rbac.Principal, in input) (id uuid.UUID, err error) {
	if err := in.validate(); err != nil {
		return uuid.Nil, err
	}
	if !covered(p, in.Permissions) {
		return uuid.Nil, errBeyond
	}
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		id, err = q.InsertRole(ctx, db.InsertRoleParams{
			TenantID: p.TenantID, Key: "custom_" + strings.ReplaceAll(uuid.NewString(), "-", ""),
			Name: in.Name, Description: in.Description, RequiresMfa: in.RequiresMFA,
		})
		if err != nil {
			return fmt.Errorf("insert role: %w", err)
		}
		if err := q.InsertRolePermissions(ctx, db.InsertRolePermissionsParams{TenantID: p.TenantID, RoleID: id, Permissions: in.texts()}); err != nil {
			return fmt.Errorf("insert permissions: %w", err)
		}
		return s.record(ctx, q, p, "role.created", id, nil, in)
	})
	return id, err
}

func (s *Service) update(ctx context.Context, p *rbac.Principal, id uuid.UUID, in input) error {
	if err := in.validate(); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		before, err := s.lockCustom(ctx, q, p, id)
		if err != nil {
			return err
		}
		if !covered(p, in.Permissions) {
			return errBeyond
		}
		if err := q.UpdateRole(ctx, db.UpdateRoleParams{
			TenantID: p.TenantID, ID: id, Name: in.Name, Description: in.Description, RequiresMfa: in.RequiresMFA,
		}); err != nil {
			return fmt.Errorf("update role: %w", err)
		}
		// A role that may now scan makes an operator of everybody who has it.
		if err := entitlement.Within(ctx, q, p.TenantID, s.Now(), func() error {
			if err := q.DeleteRolePermissions(ctx, db.DeleteRolePermissionsParams{TenantID: p.TenantID, RoleID: id}); err != nil {
				return fmt.Errorf("delete permissions: %w", err)
			}
			if err := q.InsertRolePermissions(ctx, db.InsertRolePermissionsParams{TenantID: p.TenantID, RoleID: id, Permissions: in.texts()}); err != nil {
				return fmt.Errorf("insert permissions: %w", err)
			}
			return nil
		}, entitlement.Operators); err != nil {
			return err
		}
		return s.record(ctx, q, p, "role.updated", id, before, in)
	})
}

func (s *Service) remove(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		before, err := s.lockCustom(ctx, q, p, id)
		if err != nil {
			return err
		}
		users, err := q.CountRoleUsers(ctx, db.CountRoleUsersParams{TenantID: p.TenantID, RoleID: id})
		if err != nil {
			return fmt.Errorf("count users: %w", err)
		}
		if users > 0 {
			return errInUse
		}
		if err := q.DeleteRole(ctx, db.DeleteRoleParams{TenantID: p.TenantID, ID: id}); err != nil {
			return fmt.Errorf("delete role: %w", err)
		}
		return s.record(ctx, q, p, "role.deleted", id, before, nil)
	})
}

// lockCustom reads a role that the actor may change: not built in, and with nothing that
// the actor lacks, or they could take permissions from people above them.
func (s *Service) lockCustom(ctx context.Context, q *db.Queries, p *rbac.Principal, id uuid.UUID) (input, error) {
	row, err := q.LockRole(ctx, db.LockRoleParams{TenantID: p.TenantID, ID: id})
	if database.IsNotFound(err) {
		return input{}, apperr.NotFound
	}
	if err != nil {
		return input{}, fmt.Errorf("lock role: %w", err)
	}
	if row.IsSystem {
		return input{}, errSystem
	}
	texts, err := q.ListRolePermissions(ctx, db.ListRolePermissionsParams{TenantID: p.TenantID, RoleID: id})
	if err != nil {
		return input{}, fmt.Errorf("list permissions: %w", err)
	}
	current := input{Name: row.Name, Description: row.Description, RequiresMFA: row.RequiresMfa}
	for _, text := range texts {
		current.Permissions = append(current.Permissions, rbac.Permission(text))
	}
	if !covered(p, current.Permissions) {
		return input{}, errBeyond
	}
	return current, nil
}

func (s *Service) record(ctx context.Context, q *db.Queries, p *rbac.Principal, action string, id uuid.UUID, before, after any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: p.TenantID, UserID: p.UserID, Action: action, ResourceType: "role", ResourceID: id, Before: before, After: after,
	})
}

// Routes serves role management.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/admin/permissions", httpx.Handler(s.listPermissions))
	r.Method(http.MethodGet, "/admin/roles", httpx.Handler(s.list))
	r.Method(http.MethodPost, "/admin/roles", httpx.Handler(s.handleCreate))
	r.Method(http.MethodPut, "/admin/roles/{id}", httpx.Handler(s.handleUpdate))
	r.Method(http.MethodDelete, "/admin/roles/{id}", httpx.Handler(s.handleDelete))
}

type permissionView struct {
	Key         string `json:"key"`
	Description string `json:"description"`
}

func (s *Service) listPermissions(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.RoleRead, rbac.Resource{}); err != nil {
		return err
	}
	page := httpx.Page[permissionView]{Items: []permissionView{}}
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListPermissions(r.Context())
		for _, row := range rows {
			page.Items = append(page.Items, permissionView{Key: row.Key, Description: row.Description})
		}
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

type view struct {
	ID          uuid.UUID `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"is_system"`
	RequiresMFA bool      `json:"requires_mfa"`
	Permissions []string  `json:"permissions"`
	UserCount   int64     `json:"user_count"`
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.RoleRead, rbac.Resource{}); err != nil {
		return err
	}
	page := httpx.Page[view]{Items: []view{}}
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListRoles(r.Context(), p.TenantID)
		for _, row := range rows {
			page.Items = append(page.Items, view{
				ID: row.ID, Key: row.Key, Name: row.Name, Description: row.Description, IsSystem: row.IsSystem,
				RequiresMFA: row.RequiresMfa, Permissions: row.Permissions, UserCount: row.UserCount,
			})
		}
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.RoleManage, rbac.Resource{}); err != nil {
		return err
	}
	var in input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	id, err := s.create(r.Context(), p, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
	return nil
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.RoleManage, rbac.Resource{}); err != nil {
		return err
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.update(r.Context(), p, id, in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.RoleManage, rbac.Resource{}); err != nil {
		return err
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.remove(r.Context(), p, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
