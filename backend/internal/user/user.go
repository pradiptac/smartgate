// Package user manages sign-in accounts: roles, suspension and second factors.
package user

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/entitlement"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const pageSize = 50

var (
	errSelf   = apperr.Conflict("OWN_ACCOUNT", "You cannot do this to your own account. Ask another administrator.")
	errBeyond = apperr.New(http.StatusForbidden, "EXCEEDS_OWN_PERMISSIONS", "This needs permissions that you do not hold yourself.")
	errState  = apperr.Conflict("INVALID_STATE", "The account is not in a state that allows this.")
)

// Service manages accounts.
type Service struct {
	DB  *database.DB
	Now func() time.Time
}

// Assignment is one role to give to a user. Without TenantWide it applies only within
// Scopes, so an empty list grants nothing and is rejected.
type Assignment struct {
	RoleID     uuid.UUID    `json:"role_id"`
	TenantWide bool         `json:"tenant_wide"`
	Scopes     []rbac.Scope `json:"scopes"`
}

// manage locks a user that the actor may manage. Nobody can manage themselves, so the
// last administrator cannot be lost, nor someone with permissions they lack.
func (s *Service) manage(ctx context.Context, p *rbac.Principal, id uuid.UUID, fn func(*db.Queries, db.LockUserRow, rbac.Grants) error) error {
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		target, err := q.LockUser(ctx, db.LockUserParams{TenantID: p.TenantID, ID: id})
		if database.IsNotFound(err) {
			return apperr.NotFound
		}
		if err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		if id == p.UserID {
			return errSelf
		}
		grants, err := rbac.LoadGrants(ctx, q, p.TenantID, id)
		if err != nil {
			return err
		}
		if !p.Grants.Covers(grants) {
			return errBeyond
		}
		return fn(q, target, grants)
	})
}

// SetRoles replaces a user's roles and signs them out.
func (s *Service) SetRoles(ctx context.Context, p *rbac.Principal, id uuid.UUID, assignments []Assignment) error {
	problems := apperr.Problems{}
	seen := map[uuid.UUID]bool{}
	for _, a := range assignments {
		problems.Check(!seen[a.RoleID], "roles", "A role appears twice.")
		problems.Check(a.TenantWide || len(a.Scopes) > 0, "roles", "Choose where the role applies, or make it organization-wide.")
		problems.Check(!a.TenantWide || len(a.Scopes) == 0, "roles", "An organization-wide role cannot also have scopes.")
		seen[a.RoleID] = true
	}
	problems.Check(len(assignments) <= 20, "roles", "Too many roles.")
	if err := problems.Err(); err != nil {
		return err
	}
	return s.manage(ctx, p, id, func(q *db.Queries, target db.LockUserRow, before rbac.Grants) error {
		after := rbac.Grants{}
		for _, a := range assignments {
			grant, err := s.resolve(ctx, q, p.TenantID, a)
			if err != nil {
				return err
			}
			after = append(after, grant)
		}
		if !p.Grants.Covers(after) {
			return errBeyond
		}
		if err := entitlement.Within(ctx, q, p.TenantID, s.Now(), func() error {
			if err := q.DeleteUserRoles(ctx, db.DeleteUserRolesParams{TenantID: p.TenantID, UserID: id}); err != nil {
				return fmt.Errorf("delete roles: %w", err)
			}
			for _, grant := range after {
				if err := insertGrant(ctx, q, p, id, grant); err != nil {
					return err
				}
			}
			return nil
		}, entitlement.Operators); err != nil {
			return err
		}
		if err := s.signOut(ctx, q, p.TenantID, id, "roles_changed"); err != nil {
			return err
		}
		if err := reroute(ctx, q, p.TenantID, target); err != nil {
			return err
		}
		return s.record(ctx, q, p, "user.roles_changed", id, summarize(before), summarize(after))
	})
}

func (s *Service) resolve(ctx context.Context, q *db.Queries, tenantID uuid.UUID, a Assignment) (rbac.Grant, error) {
	row, err := q.LockRole(ctx, db.LockRoleParams{TenantID: tenantID, ID: a.RoleID})
	if database.IsNotFound(err) {
		return rbac.Grant{}, apperr.Problems{"roles": "A role was not found."}.Err()
	}
	if err != nil {
		return rbac.Grant{}, fmt.Errorf("lock role: %w", err)
	}
	permissions, err := q.ListRolePermissions(ctx, db.ListRolePermissionsParams{TenantID: tenantID, RoleID: a.RoleID})
	if err != nil {
		return rbac.Grant{}, fmt.Errorf("list permissions: %w", err)
	}
	grant := rbac.Grant{RoleID: row.ID, RoleKey: row.Key, RoleName: row.Name, TenantWide: a.TenantWide}
	for _, text := range permissions {
		grant.Permissions = append(grant.Permissions, rbac.Permission(text))
	}
	seen := map[uuid.UUID]bool{}
	for _, wanted := range a.Scopes {
		if seen[wanted.ID] {
			continue
		}
		seen[wanted.ID] = true
		scope, err := rbac.ResolveScope(ctx, q, tenantID, wanted.Type, wanted.ID)
		if err != nil {
			return rbac.Grant{}, err
		}
		grant.Scopes = append(grant.Scopes, scope)
	}
	return grant, nil
}

func insertGrant(ctx context.Context, q *db.Queries, p *rbac.Principal, userID uuid.UUID, grant rbac.Grant) error {
	mode := "restricted"
	if grant.TenantWide {
		mode = "tenant"
	}
	userRoleID, err := q.InsertUserRole(ctx, db.InsertUserRoleParams{
		TenantID: p.TenantID, UserID: userID, RoleID: grant.RoleID, ScopeMode: mode, AssignedBy: &p.UserID,
	})
	if err != nil {
		return fmt.Errorf("insert role: %w", err)
	}
	for _, scope := range grant.Scopes {
		params := db.InsertRoleScopeParams{TenantID: p.TenantID, UserRoleID: userRoleID}
		switch scope.Type {
		case rbac.CompanyScope:
			params.CompanyID = &scope.ID
		case rbac.LocationScope:
			params.LocationID = &scope.ID
		case rbac.DepartmentScope:
			params.DepartmentID = &scope.ID
		case rbac.GateScope:
			params.GateID = &scope.ID
		}
		if err := q.InsertRoleScope(ctx, params); err != nil {
			return fmt.Errorf("insert scope: %w", err)
		}
	}
	return nil
}

func summarize(grants rbac.Grants) []map[string]any {
	summary := []map[string]any{}
	for _, g := range grants {
		summary = append(summary, map[string]any{"role": g.RoleKey, "tenant_wide": g.TenantWide, "scopes": g.Scopes})
	}
	return summary
}

// Suspend blocks sign-in and ends every session.
func (s *Service) Suspend(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	return s.manage(ctx, p, id, func(q *db.Queries, target db.LockUserRow, _ rbac.Grants) error {
		if target.Status == "suspended" {
			return errState
		}
		if err := s.signOut(ctx, q, p.TenantID, id, "user_suspended"); err != nil {
			return err
		}
		if err := s.setStatus(ctx, q, p, target, "suspended", "user.suspended"); err != nil {
			return err
		}
		return reroute(ctx, q, p.TenantID, target)
	})
}

// reroute passes on the requests that the user can no longer answer.
func reroute(ctx context.Context, q *db.Queries, tenantID uuid.UUID, target db.LockUserRow) error {
	if target.EmployeeID == nil {
		return nil
	}
	return booking.Reroute(ctx, q, tenantID, *target.EmployeeID)
}

// Reactivate lifts a suspension.
func (s *Service) Reactivate(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	return s.manage(ctx, p, id, func(q *db.Queries, target db.LockUserRow, _ rbac.Grants) error {
		if target.Status != "suspended" {
			return errState
		}
		return entitlement.Within(ctx, q, p.TenantID, s.Now(), func() error {
			return s.setStatus(ctx, q, p, target, "active", "user.reactivated")
		}, entitlement.Operators)
	})
}

func (s *Service) setStatus(ctx context.Context, q *db.Queries, p *rbac.Principal, target db.LockUserRow, status, action string) error {
	if err := q.SetUserStatus(ctx, db.SetUserStatusParams{TenantID: p.TenantID, ID: target.ID, Status: status}); err != nil {
		return fmt.Errorf("set status: %w", err)
	}
	return s.record(ctx, q, p, action, target.ID, map[string]string{"status": target.Status}, map[string]string{"status": status})
}

// SignOut ends every session of a user.
func (s *Service) SignOut(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	return s.manage(ctx, p, id, func(q *db.Queries, _ db.LockUserRow, _ rbac.Grants) error {
		if err := s.signOut(ctx, q, p.TenantID, id, "administrator"); err != nil {
			return err
		}
		return s.record(ctx, q, p, "user.signed_out", id, nil, nil)
	})
}

// ResetMFA removes a lost second factor and signs the user out.
func (s *Service) ResetMFA(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	return s.manage(ctx, p, id, func(q *db.Queries, _ db.LockUserRow, _ rbac.Grants) error {
		n, err := q.DeleteMFAFactors(ctx, db.DeleteMFAFactorsParams{TenantID: p.TenantID, UserID: id})
		if err != nil {
			return fmt.Errorf("delete factors: %w", err)
		}
		if n == 0 {
			return errState
		}
		if err := s.signOut(ctx, q, p.TenantID, id, "mfa_reset"); err != nil {
			return err
		}
		return s.record(ctx, q, p, "user.mfa_reset", id, nil, nil)
	})
}

// ForgetCompanyAccount lets a person connect another company account, for example after IT made
// a new one with the same address. The next sign-in with it finds the person by that address.
func (s *Service) ForgetCompanyAccount(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	return s.manage(ctx, p, id, func(q *db.Queries, _ db.LockUserRow, _ rbac.Grants) error {
		n, err := q.ForgetCompanyAccounts(ctx, db.ForgetCompanyAccountsParams{TenantID: p.TenantID, UserID: id})
		if err != nil {
			return fmt.Errorf("forget company account: %w", err)
		}
		if n == 0 {
			return errState
		}
		if err := s.signOut(ctx, q, p.TenantID, id, "company_account_reset"); err != nil {
			return err
		}
		return s.record(ctx, q, p, "user.company_account_forgotten", id, nil, nil)
	})
}

func (s *Service) signOut(ctx context.Context, q *db.Queries, tenantID, userID uuid.UUID, reason string) error {
	if _, err := q.RevokeUserSessions(ctx, db.RevokeUserSessionsParams{TenantID: tenantID, UserID: userID, Now: s.Now(), Reason: reason}); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	return nil
}

func (s *Service) record(ctx context.Context, q *db.Queries, p *rbac.Principal, action string, id uuid.UUID, before, after any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: p.TenantID, UserID: p.UserID, Action: action, ResourceType: "user", ResourceID: id, Before: before, After: after,
	})
}

// Routes serves account management.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/admin/users", httpx.Handler(s.list))
	r.Method(http.MethodGet, "/admin/users/{id}", httpx.Handler(s.get))
	r.Method(http.MethodPut, "/admin/users/{id}/roles", httpx.Handler(s.handleRoles))
	r.Method(http.MethodPost, "/admin/users/{id}/suspend", s.action(s.Suspend))
	r.Method(http.MethodPost, "/admin/users/{id}/reactivate", s.action(s.Reactivate))
	r.Method(http.MethodPost, "/admin/users/{id}/sign-out", s.action(s.SignOut))
	r.Method(http.MethodPost, "/admin/users/{id}/mfa/reset", s.action(s.ResetMFA))
	r.Method(http.MethodPost, "/admin/users/{id}/company-account/forget", s.action(s.ForgetCompanyAccount))
}

type view struct {
	ID          uuid.UUID  `json:"id"`
	DisplayName string     `json:"display_name"`
	Status      string     `json:"status"`
	EmployeeID  *uuid.UUID `json:"employee_id"`
	RoleKeys    []string   `json:"role_keys"`
	HasMFA      bool       `json:"has_mfa"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.UserRead, rbac.Resource{}); err != nil {
		return err
	}
	name, id, err := httpx.DecodeCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		return err
	}
	page := httpx.Page[view]{Items: []view{}}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListUsers(r.Context(), db.ListUsersParams{
			TenantID: p.TenantID, Search: r.URL.Query().Get("search"), AfterName: name, AfterID: id, PageSize: pageSize + 1,
		})
		if err != nil {
			return fmt.Errorf("list users: %w", err)
		}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[pageSize-1]
			page.NextCursor = httpx.EncodeCursor(last.DisplayName, last.ID.String())
		}
		for _, row := range rows {
			page.Items = append(page.Items, view{
				ID: row.ID, DisplayName: row.DisplayName, Status: row.Status, EmployeeID: row.EmployeeID,
				RoleKeys: row.RoleKeys, HasMFA: row.HasMfa, LastLoginAt: row.LastLoginAt, CreatedAt: row.CreatedAt,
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

type assignmentView struct {
	RoleID     uuid.UUID    `json:"role_id"`
	Key        string       `json:"key"`
	Name       string       `json:"name"`
	TenantWide bool         `json:"tenant_wide"`
	Scopes     []rbac.Scope `json:"scopes"`
}

// get shows an account with its roles and where each applies.
func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.UserRead, rbac.Resource{}); err != nil {
		return err
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		ID          uuid.UUID  `json:"id"`
		DisplayName string     `json:"display_name"`
		Status      string     `json:"status"`
		EmployeeID  *uuid.UUID `json:"employee_id"`
		HasMFA      bool       `json:"has_mfa"`
		// HasCompanyAccount says that the person has signed in with a company account.
		HasCompanyAccount bool             `json:"has_company_account"`
		Roles             []assignmentView `json:"roles"`
	}
	body.Roles = []assignmentView{}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		row, err := q.GetUser(r.Context(), db.GetUserParams{TenantID: p.TenantID, ID: id})
		if database.IsNotFound(err) {
			return apperr.NotFound
		}
		if err != nil {
			return fmt.Errorf("find user: %w", err)
		}
		body.ID, body.DisplayName, body.Status, body.EmployeeID = row.ID, row.DisplayName, row.Status, row.EmployeeID
		body.HasMFA, body.HasCompanyAccount = row.HasMfa, row.HasCompanyAccount
		grants, err := rbac.LoadGrants(r.Context(), q, p.TenantID, id)
		if err != nil {
			return err
		}
		for _, g := range grants {
			body.Roles = append(body.Roles, assignmentView{RoleID: g.RoleID, Key: g.RoleKey, Name: g.RoleName, TenantWide: g.TenantWide, Scopes: g.Scopes})
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, body)
	return nil
}

func (s *Service) handleRoles(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.RoleManage, rbac.Resource{}); err != nil {
		return err
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Roles []Assignment `json:"roles"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.SetRoles(r.Context(), p, id, in.Roles); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) action(run func(context.Context, *rbac.Principal, uuid.UUID) error) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		p := rbac.FromContext(r.Context())
		if err := p.Require(rbac.UserManage, rbac.Resource{}); err != nil {
			return err
		}
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		if err := run(r.Context(), p, id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}
