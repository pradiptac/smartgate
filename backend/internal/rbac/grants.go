package rbac

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
)

// Resource says where something is. Fill in every unit that contains it: a gate also has
// a location and a company. The zero Resource belongs to the tenant as a whole.
type Resource struct {
	CompanyID    uuid.UUID
	LocationID   uuid.UUID
	DepartmentID uuid.UUID
	GateID       uuid.UUID
}

// ScopeType is the kind of unit that a role assignment can be limited to.
type ScopeType string

// The scope types.
const (
	CompanyScope    ScopeType = "company"
	LocationScope   ScopeType = "location"
	DepartmentScope ScopeType = "department"
	GateScope       ScopeType = "gate"
)

// Scope is one unit that a role assignment is limited to.
type Scope struct {
	Type ScopeType `json:"type"`
	ID   uuid.UUID `json:"id"`
	// within is the unit itself together with the units that contain it.
	within Resource
}

func (s Scope) contains(r Resource) bool {
	if s.ID == uuid.Nil {
		return false
	}
	switch s.Type {
	case CompanyScope:
		return r.CompanyID == s.ID
	case LocationScope:
		return r.LocationID == s.ID
	case DepartmentScope:
		return r.DepartmentID == s.ID
	case GateScope:
		return r.GateID == s.ID
	}
	return false
}

// Grant is one role assigned to a user.
type Grant struct {
	RoleID      uuid.UUID
	RoleKey     string
	RoleName    string
	RequiresMFA bool
	TenantWide  bool
	Scopes      []Scope
	Permissions []Permission
}

// Grants is everything a user has been assigned.
type Grants []Grant

// Can reports whether the user holds a permission for a resource.
func (g Grants) Can(p Permission, r Resource) bool {
	return slices.ContainsFunc(g, func(grant Grant) bool {
		return slices.Contains(grant.Permissions, p) &&
			(grant.TenantWide || slices.ContainsFunc(grant.Scopes, func(s Scope) bool { return s.contains(r) }))
	})
}

// CanWithin reports whether the user holds a permission for a unit or for something inside
// it. Use it to show the units around the ones that a user works with.
func (g Grants) CanWithin(p Permission, r Resource) bool {
	return g.Can(p, r) || slices.ContainsFunc(g, func(grant Grant) bool {
		return slices.Contains(grant.Permissions, p) &&
			slices.ContainsFunc(grant.Scopes, func(s Scope) bool { return r.contains(s.within) })
	})
}

// contains reports whether other lies in r: everything known about r is true of other.
func (r Resource) contains(other Resource) bool {
	return r != Resource{} &&
		(r.CompanyID == uuid.Nil || r.CompanyID == other.CompanyID) &&
		(r.LocationID == uuid.Nil || r.LocationID == other.LocationID) &&
		(r.DepartmentID == uuid.Nil || r.DepartmentID == other.DepartmentID) &&
		(r.GateID == uuid.Nil || r.GateID == other.GateID)
}

// Reach is where a permission applies, in a form that a query can use as a filter.
type Reach struct {
	Everywhere  bool
	Companies   []uuid.UUID
	Locations   []uuid.UUID
	Departments []uuid.UUID
	// Gates are single gates. They say nothing about people or bookings, so only lists of
	// what happened at gates use them.
	Gates []uuid.UUID
}

// Reach returns where the user holds a permission.
func (g Grants) Reach(p Permission) Reach {
	reach := Reach{Companies: []uuid.UUID{}, Locations: []uuid.UUID{}, Departments: []uuid.UUID{}, Gates: []uuid.UUID{}}
	for _, grant := range g {
		if !slices.Contains(grant.Permissions, p) {
			continue
		}
		reach.Everywhere = reach.Everywhere || grant.TenantWide
		for _, s := range grant.Scopes {
			switch s.Type {
			case CompanyScope:
				reach.Companies = append(reach.Companies, s.ID)
			case LocationScope:
				reach.Locations = append(reach.Locations, s.ID)
			case DepartmentScope:
				reach.Departments = append(reach.Departments, s.ID)
			case GateScope:
				reach.Gates = append(reach.Gates, s.ID)
			}
		}
	}
	return reach
}

// Around is Reach for lists of who is inside. Somebody who works at one gate has to know
// about everybody at its location.
func (g Grants) Around(p Permission) Reach {
	reach := g.Reach(p)
	for _, grant := range g {
		if !slices.Contains(grant.Permissions, p) {
			continue
		}
		for _, s := range grant.Scopes {
			if s.Type == GateScope {
				reach.Locations = append(reach.Locations, s.within.LocationID)
			}
		}
	}
	return reach
}

// CanSomewhere reports whether the user holds a permission for anything at all. Use it to
// reject a request early, never as the only check on a particular resource.
func (g Grants) CanSomewhere(p Permission) bool {
	return slices.ContainsFunc(g, func(grant Grant) bool {
		return slices.Contains(grant.Permissions, p) && (grant.TenantWide || len(grant.Scopes) > 0)
	})
}

// Covers reports whether these grants include everything in other. Someone may manage a
// user, or assign a role, only if their own grants cover it.
func (g Grants) Covers(other Grants) bool {
	for _, grant := range other {
		for _, p := range grant.Permissions {
			if grant.TenantWide && !g.Can(p, Resource{}) {
				return false
			}
			if !grant.TenantWide && slices.ContainsFunc(grant.Scopes, func(s Scope) bool { return !g.Can(p, s.within) }) {
				return false
			}
		}
	}
	return true
}

// RequiresMFA reports whether any assigned role demands a second factor.
func (g Grants) RequiresMFA() bool {
	return slices.ContainsFunc(g, func(grant Grant) bool { return grant.RequiresMFA })
}

// Permissions lists every permission held anywhere, without duplicates.
func (g Grants) Permissions() []Permission {
	all := []Permission{}
	for _, grant := range g {
		if grant.TenantWide || len(grant.Scopes) > 0 {
			all = append(all, grant.Permissions...)
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// LoadGrants reads a user's grants.
func LoadGrants(ctx context.Context, q *db.Queries, tenantID, userID uuid.UUID) (Grants, error) {
	rows, err := q.ListUserGrants(ctx, db.ListUserGrantsParams{TenantID: tenantID, UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("list grants: %w", err)
	}
	grants := make(Grants, 0, len(rows))
	index := map[uuid.UUID]int{}
	restricted := false
	for _, row := range rows {
		grant := Grant{
			RoleID: row.RoleID, RoleKey: row.Key, RoleName: row.Name, RequiresMFA: row.RequiresMfa,
			TenantWide: row.ScopeMode == "tenant", Scopes: []Scope{},
		}
		for _, p := range row.Permissions {
			grant.Permissions = append(grant.Permissions, Permission(p))
		}
		restricted = restricted || !grant.TenantWide
		index[row.UserRoleID] = len(grants)
		grants = append(grants, grant)
	}
	if !restricted {
		return grants, nil
	}

	scopes, err := q.ListUserScopes(ctx, db.ListUserScopesParams{TenantID: tenantID, UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("list scopes: %w", err)
	}
	for _, row := range scopes {
		scope := Scope{within: Resource{CompanyID: row.WithinCompanyID, LocationID: row.WithinLocationID}}
		switch {
		case row.GateID != nil:
			scope.Type, scope.ID, scope.within.GateID = GateScope, *row.GateID, *row.GateID
		case row.DepartmentID != nil:
			scope.Type, scope.ID, scope.within.DepartmentID = DepartmentScope, *row.DepartmentID, *row.DepartmentID
		case row.LocationID != nil:
			scope.Type, scope.ID = LocationScope, *row.LocationID
		case row.CompanyID != nil:
			scope.Type, scope.ID = CompanyScope, *row.CompanyID
		}
		grant := &grants[index[row.UserRoleID]]
		grant.Scopes = append(grant.Scopes, scope)
	}
	return grants, nil
}

// ResolveScope looks up a scope named by a client and fills in the units around it.
// A unit of another tenant is reported as not found, like one that does not exist.
func ResolveScope(ctx context.Context, q *db.Queries, tenantID uuid.UUID, t ScopeType, id uuid.UUID) (Scope, error) {
	scope := Scope{Type: t, ID: id}
	var err error
	switch t {
	case CompanyScope:
		scope.within.CompanyID, err = q.GetCompanyResource(ctx, db.GetCompanyResourceParams{TenantID: tenantID, ID: id})
	case LocationScope:
		var row db.GetLocationResourceRow
		row, err = q.GetLocationResource(ctx, db.GetLocationResourceParams{TenantID: tenantID, ID: id})
		scope.within = Resource{CompanyID: row.CompanyID, LocationID: row.LocationID}
	case DepartmentScope:
		var row db.GetDepartmentResourceRow
		row, err = q.GetDepartmentResource(ctx, db.GetDepartmentResourceParams{TenantID: tenantID, ID: id})
		scope.within = Resource{CompanyID: row.CompanyID, DepartmentID: row.DepartmentID}
	case GateScope:
		var row db.GetGateResourceRow
		row, err = q.GetGateResource(ctx, db.GetGateResourceParams{TenantID: tenantID, ID: id})
		scope.within = Resource{CompanyID: row.CompanyID, LocationID: row.LocationID, GateID: row.GateID}
	default:
		return Scope{}, apperr.Problems{"scopes": "Unknown scope type."}.Err()
	}
	if database.IsNotFound(err) {
		return Scope{}, apperr.Problems{"scopes": "A company, location, department or gate was not found."}.Err()
	}
	if err != nil {
		return Scope{}, fmt.Errorf("resolve scope: %w", err)
	}
	return scope, nil
}

// Resource returns the unit itself together with the units that contain it.
func (s Scope) Resource() Resource { return s.within }
