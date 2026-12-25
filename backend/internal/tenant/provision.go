package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

// NewTenant describes a customer to set up.
type NewTenant struct {
	Slug       string
	Name       string
	Timezone   string
	Mode       string
	AdminName  string
	AdminEmail string
	// Actor is recorded in the platform audit log.
	Actor string
}

// Provisioned holds the IDs that setup created.
type Provisioned struct {
	TenantID   uuid.UUID
	CompanyID  uuid.UUID
	LocationID uuid.UUID
	GateID     uuid.UUID
	AdminID    uuid.UUID
	Roles      map[string]uuid.UUID
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{1,61}[a-z0-9])$`)

// Provision sets up a tenant that a small office can use at once: one company, location,
// reception desk and gate, the built-in roles, and an invitation for the administrator.
// extra runs in the same transaction and may be nil.
func Provision(ctx context.Context, d *database.DB, box *secrets.Box, in NewTenant, extra func(*db.Queries, Provisioned) error) (Provisioned, error) {
	email, emailOK := contact.Normalize(contact.Email, in.AdminEmail, "")
	_, zoneErr := time.LoadLocation(in.Timezone)
	problems := apperr.Problems{}
	problems.Check(slugPattern.MatchString(in.Slug), "slug", "Use 3 to 63 lower-case letters, digits and hyphens.")
	// These follow /public/ in the addresses of the API.
	problems.Check(in.Slug != "bookings" && in.Slug != "passes", "slug", "This name is reserved. Choose another.")
	problems.Check(strings.TrimSpace(in.Name) != "", "name", "Enter a name.")
	problems.Check(strings.TrimSpace(in.AdminName) != "", "admin_name", "Enter a name.")
	problems.Check(emailOK, "admin_email", "Enter a valid email address.")
	problems.Check(in.Timezone != "" && zoneErr == nil, "timezone", "Enter an IANA time zone, such as Asia/Kolkata.")
	problems.Check(in.Actor != "", "actor", "Say who is setting this up.")
	if err := problems.Err(); err != nil {
		return Provisioned{}, err
	}

	result := Provisioned{Roles: map[string]uuid.UUID{}}
	err := d.CreateTenant(ctx, func(q *db.Queries) (uuid.UUID, error) {
		id, err := q.InsertTenant(ctx, db.InsertTenantParams{Slug: in.Slug, Name: in.Name, Timezone: in.Timezone, DeploymentMode: in.Mode})
		if database.IsUniqueViolation(err, "tenants_slug_key") {
			return id, apperr.Conflict("SLUG_TAKEN", "Another tenant already uses this ID.")
		}
		return id, err
	}, func(q *db.Queries, tenantID uuid.UUID) (err error) {
		result.TenantID = tenantID
		if err := q.InsertTenantSettings(ctx, tenantID); err != nil {
			return fmt.Errorf("settings: %w", err)
		}
		if result.CompanyID, err = q.InsertCompany(ctx, db.InsertCompanyParams{TenantID: tenantID, Name: in.Name}); err != nil {
			return fmt.Errorf("company: %w", err)
		}
		if result.LocationID, err = q.InsertLocation(ctx, db.InsertLocationParams{
			TenantID: tenantID, CompanyID: result.CompanyID, Name: "Main office", Timezone: in.Timezone,
		}); err != nil {
			return fmt.Errorf("location: %w", err)
		}
		if _, err = q.InsertReceptionDesk(ctx, db.InsertReceptionDeskParams{TenantID: tenantID, LocationID: result.LocationID, Name: "Reception"}); err != nil {
			return fmt.Errorf("desk: %w", err)
		}
		if result.GateID, err = q.InsertGate(ctx, db.InsertGateParams{
			TenantID: tenantID, LocationID: result.LocationID, Name: "Main gate", GateType: "both",
		}); err != nil {
			return fmt.Errorf("gate: %w", err)
		}
		for _, role := range rbac.SystemRoles {
			id, err := q.InsertRole(ctx, db.InsertRoleParams{
				TenantID: tenantID, Key: role.Key, Name: role.Name, Description: role.Description, IsSystem: true, RequiresMfa: role.RequiresMFA,
			})
			if err != nil {
				return fmt.Errorf("role %s: %w", role.Key, err)
			}
			permissions := make([]string, len(role.Permissions))
			for i, p := range role.Permissions {
				permissions[i] = string(p)
			}
			if err := q.InsertRolePermissions(ctx, db.InsertRolePermissionsParams{TenantID: tenantID, RoleID: id, Permissions: permissions}); err != nil {
				return fmt.Errorf("permissions of %s: %w", role.Key, err)
			}
			result.Roles[role.Key] = id
		}
		if result.AdminID, err = q.InsertUser(ctx, db.InsertUserParams{TenantID: tenantID, DisplayName: in.AdminName, Status: "invited"}); err != nil {
			return fmt.Errorf("administrator: %w", err)
		}
		if err := q.InsertUserIdentity(ctx, db.InsertUserIdentityParams{
			TenantID: tenantID, UserID: result.AdminID, IdentityType: string(contact.Email), Value: email,
		}); err != nil {
			return fmt.Errorf("administrator identity: %w", err)
		}
		if _, err := q.InsertUserRole(ctx, db.InsertUserRoleParams{
			TenantID: tenantID, UserID: result.AdminID, RoleID: result.Roles[rbac.RoleTenantAdmin], ScopeMode: "tenant",
		}); err != nil {
			return fmt.Errorf("administrator role: %w", err)
		}
		token, err := auth.CreatePasswordLink(ctx, q, tenantID, result.AdminID, auth.Invitation, time.Now(), auth.InvitationLifetime)
		if err != nil {
			return err
		}
		if err := outbox.Add(ctx, q, box, outbox.Event{
			TenantID: tenantID, Type: auth.EventPasswordLink, ExpiresAt: time.Now().Add(auth.InvitationLifetime),
			Payload: auth.PasswordLinkPayload{Purpose: auth.Invitation, ContactType: contact.Email, TenantName: in.Name, TenantSlug: in.Slug},
			Secret:  auth.PasswordLinkSecret{To: email, Token: token},
		}); err != nil {
			return err
		}
		details, err := json.Marshal(map[string]string{"slug": in.Slug, "mode": in.Mode})
		if err != nil {
			return err
		}
		if err := q.InsertPlatformAuditLog(ctx, db.InsertPlatformAuditLogParams{
			Actor: in.Actor, Action: "tenant.created", AffectedTenant: &tenantID, Details: details,
		}); err != nil {
			return fmt.Errorf("audit: %w", err)
		}
		if extra != nil {
			return extra(q, result)
		}
		return nil
	})
	return result, err
}
