package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

const (
	minPasswordLength = 12
	maxPasswordLength = 128
	resetLifetime     = 30 * time.Minute
	// InvitationLifetime is how long an invitation link works.
	InvitationLifetime = 7 * 24 * time.Hour
)

// Purposes of a password link.
const (
	Invitation    = "invitation"
	PasswordReset = "password_reset"
)

var (
	forgotIP      = ratelimit.Rule{Name: "forgot-ip", Limit: 20, Window: time.Hour}
	forgotAccount = ratelimit.Rule{Name: "forgot-account", Limit: 3, Window: time.Hour}
	setPasswordIP = ratelimit.Rule{Name: "set-password-ip", Limit: 30, Window: time.Hour}
	errLink       = apperr.New(http.StatusUnprocessableEntity, "INVALID_LINK", "This link has expired or was already used. Request a new one.")
)

// EventPasswordLink asks the worker to send an invitation or reset link.
const EventPasswordLink = "auth.password_link"

// PasswordLinkPayload is the readable part of EventPasswordLink.
type PasswordLinkPayload struct {
	Purpose     string       `json:"purpose"`
	ContactType contact.Type `json:"contact_type"`
	TenantName  string       `json:"tenant_name"`
	TenantSlug  string       `json:"tenant_slug"`
}

// PasswordLinkSecret is the encrypted part of EventPasswordLink.
type PasswordLinkSecret struct {
	To    string `json:"to"`
	Token string `json:"token"`
}

// PasswordLinkURL is the page that sets a password. The token is in the fragment, which
// browsers never send to a server, so it stays out of logs and Referer headers.
func PasswordLinkURL(adminWebURL, token string) string {
	return strings.TrimSuffix(adminWebURL, "/") + "/set-password#token=" + url.QueryEscape(token)
}

// ForgotPassword sends a reset link if the account exists. The caller learns nothing.
func (s *Service) ForgotPassword(ctx context.Context, tenantSlug, identifier string) error {
	if err := s.Limiter.Check(ctx, forgotIP, audit.RequestFrom(ctx).IP.String()); err != nil {
		return err
	}
	kind, value, ok := contact.Guess(identifier, s.Region)
	tenant, found, err := s.DB.ResolveTenant(ctx, tenantSlug)
	if err != nil {
		return err
	}
	if !ok || !found || tenant.Status != "active" {
		return nil
	}
	key := fmt.Sprintf("%x", s.Box.Lookup(tenant.ID, "forgot", value))
	if err := s.Limiter.Check(ctx, forgotAccount, key); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, tenant.ID, func(q *db.Queries) error {
		user, err := q.FindLoginUser(ctx, db.FindLoginUserParams{TenantID: tenant.ID, IdentityType: string(kind), Value: value})
		// Somebody whose invitation ran out gets a new link here too.
		if database.IsNotFound(err) || err == nil && (user.Status == "suspended" || !user.EmployeeActive) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find user: %w", err)
		}
		token, err := CreatePasswordLink(ctx, q, tenant.ID, user.ID, PasswordReset, s.Now(), resetLifetime)
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{
			TenantID: tenant.ID, Action: "auth.password_reset_requested", ResourceType: "user", ResourceID: user.ID,
		}); err != nil {
			return err
		}
		return outbox.Add(ctx, q, s.Box, outbox.Event{
			TenantID: tenant.ID, Type: EventPasswordLink, ExpiresAt: s.Now().Add(resetLifetime),
			Payload: PasswordLinkPayload{Purpose: PasswordReset, ContactType: kind, TenantName: tenant.Name, TenantSlug: tenantSlug},
			Secret:  PasswordLinkSecret{To: value, Token: token},
		})
	})
}

// CreatePasswordLink makes a single-use token. Earlier links of the user stop working.
func CreatePasswordLink(ctx context.Context, q *db.Queries, tenantID, userID uuid.UUID, purpose string, now time.Time, life time.Duration) (string, error) {
	if err := q.SupersedeActionTokens(ctx, db.SupersedeActionTokensParams{TenantID: tenantID, UserID: userID, Now: now}); err != nil {
		return "", fmt.Errorf("supersede links: %w", err)
	}
	token, hash := secrets.NewTenantToken(tenantID)
	if err := q.InsertActionToken(ctx, db.InsertActionTokenParams{
		TenantID: tenantID, UserID: userID, Purpose: purpose, TokenHash: hash, ExpiresAt: now.Add(life),
	}); err != nil {
		return "", fmt.Errorf("insert link: %w", err)
	}
	return token, nil
}

// SetPassword spends a link and ends every session of the user.
func (s *Service) SetPassword(ctx context.Context, token, password string) error {
	if err := s.Limiter.Check(ctx, setPasswordIP, audit.RequestFrom(ctx).IP.String()); err != nil {
		return err
	}
	if err := checkPasswordStrength(password); err != nil {
		return err
	}
	tenantID, ok := secrets.TokenTenant(token)
	if !ok {
		return errLink
	}
	hash, now := secrets.HashPassword(password), s.Now()
	return s.DB.InTenant(ctx, tenantID, func(q *db.Queries) error {
		link, err := q.UseActionToken(ctx, db.UseActionTokenParams{TenantID: tenantID, TokenHash: secrets.HashToken(token), Now: now})
		if database.IsNotFound(err) {
			return errLink
		}
		if err != nil {
			return fmt.Errorf("use link: %w", err)
		}
		if err := q.SetPassword(ctx, db.SetPasswordParams{TenantID: tenantID, ID: link.UserID, PasswordHash: hash, Now: now}); err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if _, err := q.RevokeUserSessions(ctx, db.RevokeUserSessionsParams{TenantID: tenantID, UserID: link.UserID, Now: now, Reason: "password_changed"}); err != nil {
			return fmt.Errorf("revoke sessions: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: tenantID, UserID: link.UserID, Action: "auth.password_set", ResourceType: "user", ResourceID: link.UserID,
			After: map[string]string{"purpose": link.Purpose},
		})
	})
}

// Length matters far more than character classes, so that is what is checked, together
// with a guard against repeated characters.
func checkPasswordStrength(password string) error {
	distinct := map[rune]bool{}
	for _, r := range password {
		distinct[r] = true
	}
	problems := apperr.Problems{}
	problems.Check(len([]rune(password)) >= minPasswordLength, "password", fmt.Sprintf("Use at least %d characters.", minPasswordLength))
	problems.Check(len(password) <= maxPasswordLength, "password", "The password is too long.")
	problems.Check(len(distinct) >= 6, "password", "Use more different characters.")
	return problems.Err()
}
