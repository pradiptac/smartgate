package rbac

import (
	"context"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
)

// Principal is the signed-in user of a request. It is built from the database and never
// from anything the client claims.
type Principal struct {
	TenantID     uuid.UUID
	TenantName   string
	TenantSlug   string
	UserID       uuid.UUID
	DisplayName  string
	EmployeeID   *uuid.UUID
	SessionID    uuid.UUID
	ClientType   string
	DeviceID     *uuid.UUID
	DeviceStatus string
	Grants       Grants
}

// Require returns Forbidden unless the user holds a permission for a resource.
func (p *Principal) Require(permission Permission, r Resource) error {
	if !p.Grants.Can(permission, r) {
		return apperr.Forbidden
	}
	return nil
}

type principalKey struct{}

// WithPrincipal stores the principal in a context.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// FromContext returns the principal. It panics when the route has no authentication
// middleware, because serving such a request would be worse.
func FromContext(ctx context.Context) *Principal {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	if !ok {
		panic("rbac: route is missing the authentication middleware")
	}
	return p
}
