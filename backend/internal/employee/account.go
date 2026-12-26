package employee

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

var (
	invitations = ratelimit.Rule{Name: "invite-employee", Limit: 5, Window: time.Hour}

	errSelf      = apperr.Conflict("OWN_ACCOUNT", "You cannot do this to your own account. Ask another administrator.")
	errBeyond    = apperr.New(http.StatusForbidden, "EXCEEDS_OWN_PERMISSIONS", "This person's account has permissions that you do not hold yourself. Ask an administrator.")
	errHasAccess = apperr.Conflict("ALREADY_JOINED", "This person already has an account.")
	errNotActive = apperr.Conflict("INVALID_STATE", "Activate this person first.")
	errNoContact = apperr.Problems{"work_email": "Add a work email or mobile number first."}.Err()
)

const identityTaken = "Another account signs in with this."

// mayManageAccount keeps a person from taking over, or locking out, someone with more
// permissions. The Employee role does not count: it covers only a person's own visitors,
// and whoever manages employees would otherwise need it to manage anyone at all.
func mayManageAccount(ctx context.Context, q *db.Queries, p *rbac.Principal, userID *uuid.UUID) error {
	if userID == nil {
		return nil
	}
	grants, err := rbac.LoadGrants(ctx, q, p.TenantID, *userID)
	if err != nil {
		return err
	}
	grants = slices.DeleteFunc(grants, func(g rbac.Grant) bool { return g.RoleKey == rbac.RoleEmployee })
	if !p.Grants.Covers(grants) {
		return errBeyond
	}
	return nil
}

// inviteAgain sends the first invitation, or a new one that replaces it.
func (s *Service) inviteAgain(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		row, err := lock(ctx, q, p, rbac.EmployeeCreate, id)
		if err != nil {
			return err
		}
		if err := s.Limiter.Check(ctx, invitations, id.String()); err != nil {
			return err
		}
		return s.invite(ctx, q, p, row)
	})
}

// invite gives an employee an account with the Employee role, and sends a link to set a
// password. The link proves that the address is theirs, so only that address signs in.
func (s *Service) invite(ctx context.Context, q *db.Queries, p *rbac.Principal, row db.ListEmployeesRow) error {
	if row.Status != active {
		return errNotActive
	}
	if row.UserID != nil {
		if *row.UserStatus != "invited" {
			return errHasAccess
		}
		identities, err := q.ListUserIdentities(ctx, db.ListUserIdentitiesParams{TenantID: p.TenantID, UserID: *row.UserID})
		if err != nil {
			return fmt.Errorf("list identities: %w", err)
		}
		if len(identities) == 0 {
			return errNoContact
		}
		return s.sendInvitation(ctx, q, p, row.ID, *row.UserID, contact.Type(identities[0].IdentityType), identities[0].Value)
	}

	kind, value := signInContact(row.WorkEmail, row.WorkMobile)
	if value == nil {
		return errNoContact
	}
	userID, err := q.InsertUser(ctx, db.InsertUserParams{TenantID: p.TenantID, DisplayName: row.FullName, Status: "invited", EmployeeID: &row.ID})
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	if err := q.InsertUserIdentity(ctx, db.InsertUserIdentityParams{
		TenantID: p.TenantID, UserID: userID, IdentityType: string(kind), Value: *value,
	}); err != nil {
		return identityProblem(err, kind)
	}
	roleID, err := q.GetRoleIDByKey(ctx, db.GetRoleIDByKeyParams{TenantID: p.TenantID, Key: rbac.RoleEmployee})
	if err != nil {
		return fmt.Errorf("find role: %w", err)
	}
	if _, err := q.InsertUserRole(ctx, db.InsertUserRoleParams{
		TenantID: p.TenantID, UserID: userID, RoleID: roleID, ScopeMode: "tenant", AssignedBy: &p.UserID,
	}); err != nil {
		return fmt.Errorf("insert role: %w", err)
	}
	return s.sendInvitation(ctx, q, p, row.ID, userID, kind, *value)
}

func (s *Service) sendInvitation(ctx context.Context, q *db.Queries, p *rbac.Principal, employeeID, userID uuid.UUID, kind contact.Type, to string) error {
	token, err := auth.CreatePasswordLink(ctx, q, p.TenantID, userID, auth.Invitation, s.Now(), auth.InvitationLifetime)
	if err != nil {
		return err
	}
	if err := outbox.Add(ctx, q, s.Box, outbox.Event{
		TenantID: p.TenantID, Type: auth.EventPasswordLink, ExpiresAt: s.Now().Add(auth.InvitationLifetime),
		Payload: auth.PasswordLinkPayload{Purpose: auth.Invitation, ContactType: kind, TenantName: p.TenantName, TenantSlug: p.TenantSlug},
		Secret:  auth.PasswordLinkSecret{To: to, Token: token},
	}); err != nil {
		return err
	}
	return record(ctx, q, p, "employee.invited", employeeID, nil, map[string]any{"user_id": userID, "sent_by": kind})
}

// updateAccount keeps the account of an employee in step with new details. Whoever signs in
// with an address that changes must use the new one.
func (s *Service) updateAccount(ctx context.Context, q *db.Queries, p *rbac.Principal, before db.ListEmployeesRow, after details) error {
	if before.UserID == nil {
		return nil
	}
	userID := *before.UserID
	if after.FullName != before.FullName {
		if err := q.SetUserName(ctx, db.SetUserNameParams{TenantID: p.TenantID, ID: userID, DisplayName: after.FullName}); err != nil {
			return fmt.Errorf("rename user: %w", err)
		}
	}
	identities, err := q.ListUserIdentities(ctx, db.ListUserIdentitiesParams{TenantID: p.TenantID, UserID: userID})
	if err != nil {
		return fmt.Errorf("list identities: %w", err)
	}
	for _, identity := range identities {
		kind, was, now, field := contact.Email, before.WorkEmail, after.WorkEmail, "work_email"
		if identity.IdentityType == string(contact.Mobile) {
			kind, was, now, field = contact.Mobile, before.WorkMobile, after.WorkMobile, "work_mobile"
		}
		if was == nil || *was != identity.Value || now != nil && *now == *was {
			continue
		}
		if now == nil {
			return apperr.Problems{field: "This person signs in with this. Enter a new one instead of removing it."}.Err()
		}
		if userID == p.UserID {
			return errSelf
		}
		if err := mayManageAccount(ctx, q, p, &userID); err != nil {
			return err
		}
		if err := q.UpdateUserIdentity(ctx, db.UpdateUserIdentityParams{TenantID: p.TenantID, UserID: userID, IdentityType: string(kind), Value: *now}); err != nil {
			return identityProblem(err, kind)
		}
		// The company account belonged to the old address. The new address finds the right one.
		if kind == contact.Email {
			if _, err := q.ForgetCompanyAccounts(ctx, db.ForgetCompanyAccountsParams{TenantID: p.TenantID, UserID: userID}); err != nil {
				return fmt.Errorf("forget company account: %w", err)
			}
		}
		if err := s.endAccess(ctx, q, p.TenantID, userID, "sign_in_changed"); err != nil {
			return err
		}
		if *before.UserStatus == "invited" && before.Status == active {
			if err := s.sendInvitation(ctx, q, p, before.ID, userID, kind, *now); err != nil {
				return err
			}
		}
	}
	return nil
}

func identityProblem(err error, kind contact.Type) error {
	if database.IsUniqueViolation(err, "user_identities_tenant_id_identity_type_issuer_value_key") {
		return apperr.Problems{"work_" + string(kind): identityTaken}.Err()
	}
	return fmt.Errorf("save identity: %w", err)
}

// endAccess ends every session and voids links that were sent.
func (s *Service) endAccess(ctx context.Context, q *db.Queries, tenantID, userID uuid.UUID, reason string) error {
	if _, err := q.RevokeUserSessions(ctx, db.RevokeUserSessionsParams{TenantID: tenantID, UserID: userID, Now: s.Now(), Reason: reason}); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	if err := q.SupersedeActionTokens(ctx, db.SupersedeActionTokensParams{TenantID: tenantID, UserID: userID, Now: s.Now()}); err != nil {
		return fmt.Errorf("void links: %w", err)
	}
	return nil
}
