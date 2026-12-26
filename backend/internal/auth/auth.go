// Package auth signs staff in and keeps their sessions.
package auth

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/oidc"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

// Client types. They decide how long a session lasts and how tokens are delivered.
const (
	Web            = "web"
	EmployeeMobile = "employee_mobile"
	SecurityMobile = "security_mobile"
)

type lifetime struct {
	// total is the longest a session can last; idle is how long it survives unused.
	total, idle time.Duration
}

var lifetimes = map[string]lifetime{
	Web:            {total: 12 * time.Hour, idle: 2 * time.Hour},
	EmployeeMobile: {total: 30 * 24 * time.Hour, idle: 14 * 24 * time.Hour},
	// A guard signs in for a shift. The phone may be shared.
	SecurityMobile: {total: 12 * time.Hour, idle: 4 * time.Hour},
}

const (
	// pendingLifetime is how long a user has to complete the second factor.
	pendingLifetime = 10 * time.Minute
	maxFailures     = 10
	lockDuration    = 15 * time.Minute
	maxSessions     = 10
	// refreshLeeway accepts a refresh token again shortly after use, for a phone that lost
	// the response on a bad network. Later use means that the token was copied.
	refreshLeeway = 10 * time.Second
)

var (
	loginIP      = ratelimit.Rule{Name: "login-ip", Limit: 100, Window: 15 * time.Minute}
	loginAccount = ratelimit.Rule{Name: "login-account", Limit: 20, Window: 15 * time.Minute}
	refreshIP    = ratelimit.Rule{Name: "refresh-ip", Limit: 600, Window: 15 * time.Minute}
	mfaUser      = ratelimit.Rule{Name: "mfa-user", Limit: 10, Window: 5 * time.Minute}
)

// One answer for every cause, so that it does not reveal which accounts exist.
var errCredentials = apperr.New(http.StatusUnauthorized, "INVALID_CREDENTIALS",
	"The details do not match an account, or the account is temporarily locked.")

// Service implements sign-in, sessions and account recovery.
type Service struct {
	DB      *database.DB
	Box     *secrets.Box
	Tokens  *Tokens
	Limiter *ratelimit.Limiter
	Region  string
	Now     func() time.Time
	// Companies and WebApps, with the address of each, serve sign-in with company accounts.
	Companies *oidc.Client
	WebApps   map[string]string
}

// The web apps that people sign in to.
const (
	AdminWeb     = "admin"
	ReceptionWeb = "reception"
)

// LoginRequest is what a user signs in with.
type LoginRequest struct {
	Tenant     string `json:"tenant"`
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
	ClientType string `json:"client_type"`
	// DeviceToken identifies a registered device. It is optional.
	DeviceToken string `json:"device_token"`
}

// NextStep tells the client what to show after a sign-in step.
type NextStep string

// The next steps.
const (
	StepDone       NextStep = "none"
	StepMFA        NextStep = "mfa_verify"
	StepMFAEnroll  NextStep = "mfa_enroll"
	bearerTokenTyp          = "Bearer"
)

// Session is the result of a sign-in step or a refresh. RefreshToken is empty until the
// user has completed the second factor.
type Session struct {
	AccessToken      string    `json:"access_token"`
	TokenType        string    `json:"token_type"`
	ExpiresAt        time.Time `json:"expires_at"`
	Next             NextStep  `json:"next"`
	RefreshToken     string    `json:"refresh_token,omitempty"`
	refreshExpiresAt time.Time
	clientType       string
}

// Login checks a password and opens a session.
func (s *Service) Login(ctx context.Context, in LoginRequest) (*Session, error) {
	problems := apperr.Problems{}
	problems.Check(in.Tenant != "", "tenant", "Enter your organization's ID.")
	problems.Check(in.Identifier != "", "identifier", "Enter your work email or mobile number.")
	problems.Check(in.Password != "" && len(in.Password) <= maxPasswordLength, "password", "Enter your password.")
	_, ok := lifetimes[in.ClientType]
	problems.Check(ok, "client_type", "Unknown client type.")
	if err := problems.Err(); err != nil {
		return nil, err
	}
	if err := s.Limiter.Check(ctx, loginIP, audit.RequestFrom(ctx).IP.String()); err != nil {
		return nil, err
	}
	kind, value, valid := contact.Guess(in.Identifier, s.Region)
	tenant, found, err := s.DB.ResolveTenant(ctx, in.Tenant)
	if err != nil {
		return nil, err
	}
	if !valid || !found || tenant.Status != "active" {
		secrets.CheckPassword(in.Password, nil)
		return nil, errCredentials
	}
	accountKey := fmt.Sprintf("%x", s.Box.Lookup(tenant.ID, "login", value))
	if err := s.Limiter.Check(ctx, loginAccount, accountKey); err != nil {
		return nil, err
	}

	var user db.FindLoginUserRow
	err = s.DB.InTenant(ctx, tenant.ID, func(q *db.Queries) (err error) {
		user, err = q.FindLoginUser(ctx, db.FindLoginUserParams{TenantID: tenant.ID, IdentityType: string(kind), Value: value})
		if database.IsNotFound(err) {
			return nil
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}
	// Hashing takes tens of milliseconds, so it runs outside any transaction.
	now := s.Now()
	passwordOK := secrets.CheckPassword(in.Password, user.PasswordHash)
	locked := user.LockedUntil != nil && now.Before(*user.LockedUntil)
	if user.ID == uuid.Nil || !passwordOK || locked || user.Status != "active" || !user.EmployeeActive {
		return nil, s.loginFailed(ctx, tenant.ID, user.ID, !passwordOK && !locked)
	}

	var session *Session
	err = s.DB.InTenant(ctx, tenant.ID, func(q *db.Queries) (err error) {
		var who identity
		session, who, err = s.open(ctx, q, tenant.ID, user.ID, in.ClientType, in.DeviceToken)
		if err != nil || session.Next == StepDone {
			return err
		}
		return s.record(ctx, q, who, "auth.password_accepted")
	})
	return session, err
}

// open begins a session for a user who has shown who they are. It is complete unless they
// need a second factor.
func (s *Service) open(ctx context.Context, q *db.Queries, tenantID, userID uuid.UUID, clientType, deviceToken string) (*Session, identity, error) {
	now, request := s.Now(), audit.RequestFrom(ctx)
	var deviceID *uuid.UUID
	if deviceToken != "" {
		id, err := q.FindDeviceByCredential(ctx, db.FindDeviceByCredentialParams{
			TenantID: tenantID, CredentialHash: secrets.HashToken(deviceToken),
		})
		if err != nil && !database.IsNotFound(err) {
			return nil, identity{}, fmt.Errorf("find device: %w", err)
		}
		// A revoked or unknown device gives a session without one. Gate operations
		// need an active device, so the user has to register it again.
		if err == nil {
			deviceID = &id
		}
	}
	var userAgent *string
	if request.UserAgent != "" {
		userAgent = &request.UserAgent
	}
	sessionID, err := q.CreateSession(ctx, db.CreateSessionParams{
		TenantID: tenantID, UserID: userID, DeviceID: deviceID, ClientType: clientType,
		IpAddress: request.Address(), UserAgent: userAgent, Now: now, ExpiresAt: now.Add(pendingLifetime),
	})
	if err != nil {
		return nil, identity{}, fmt.Errorf("create session: %w", err)
	}
	who := identity{tenantID: tenantID, userID: userID, sessionID: sessionID}
	_, next, err := s.load(ctx, q, who, now)
	if err != nil {
		return nil, identity{}, err
	}
	var session *Session
	if next == StepDone {
		session, err = s.activate(ctx, q, who, clientType, now, now.Add(lifetimes[clientType].total))
	} else {
		session, err = s.issue(who, clientType, next, now)
	}
	return session, who, err
}

// loginFailed records a failure and always returns an error.
func (s *Service) loginFailed(ctx context.Context, tenantID, userID uuid.UUID, count bool) error {
	now := s.Now()
	err := s.DB.InTenant(ctx, tenantID, func(q *db.Queries) error {
		if userID != uuid.Nil && count {
			if err := q.RecordLoginFailure(ctx, db.RecordLoginFailureParams{
				TenantID: tenantID, ID: userID, Now: now, MaxFailures: maxFailures, LockUntil: now.Add(lockDuration),
			}); err != nil {
				return fmt.Errorf("record failure: %w", err)
			}
		}
		return audit.Record(ctx, q, audit.Event{TenantID: tenantID, Action: "auth.login_failed", ResourceType: "user", ResourceID: userID})
	})
	if err != nil {
		return err
	}
	return errCredentials
}

// activate completes a sign-in: the session gets its full life and a refresh token.
func (s *Service) activate(ctx context.Context, q *db.Queries, who identity, clientType string, now, expiresAt time.Time) (*Session, error) {
	if err := q.ExtendSession(ctx, db.ExtendSessionParams{TenantID: who.tenantID, ID: who.sessionID, ExpiresAt: expiresAt}); err != nil {
		return nil, fmt.Errorf("extend session: %w", err)
	}
	if err := q.RecordLoginSuccess(ctx, db.RecordLoginSuccessParams{TenantID: who.tenantID, ID: who.userID, Now: now}); err != nil {
		return nil, fmt.Errorf("record login: %w", err)
	}
	if err := q.RevokeExcessSessions(ctx, db.RevokeExcessSessionsParams{TenantID: who.tenantID, UserID: who.userID, Now: now, Keep: maxSessions}); err != nil {
		return nil, fmt.Errorf("limit sessions: %w", err)
	}
	if err := s.record(ctx, q, who, "auth.login"); err != nil {
		return nil, err
	}
	return s.issueWithRefresh(ctx, q, who, clientType, StepDone, now, expiresAt)
}

func (s *Service) issue(who identity, clientType string, next NextStep, now time.Time) (*Session, error) {
	token, expires, err := s.Tokens.sign(who, now)
	if err != nil {
		return nil, err
	}
	return &Session{AccessToken: token, TokenType: bearerTokenTyp, ExpiresAt: expires, Next: next, clientType: clientType}, nil
}

func (s *Service) issueWithRefresh(ctx context.Context, q *db.Queries, who identity, clientType string, next NextStep, now, sessionEnd time.Time) (*Session, error) {
	session, err := s.issue(who, clientType, next, now)
	if err != nil {
		return nil, err
	}
	if err := q.UseRefreshTokens(ctx, db.UseRefreshTokensParams{TenantID: who.tenantID, SessionID: who.sessionID, Now: now}); err != nil {
		return nil, fmt.Errorf("retire refresh token: %w", err)
	}
	token, hash := secrets.NewTenantToken(who.tenantID)
	expires := now.Add(lifetimes[clientType].idle)
	if expires.After(sessionEnd) {
		expires = sessionEnd
	}
	if err := q.InsertRefreshToken(ctx, db.InsertRefreshTokenParams{
		TenantID: who.tenantID, SessionID: who.sessionID, TokenHash: hash, ExpiresAt: expires,
	}); err != nil {
		return nil, fmt.Errorf("insert refresh token: %w", err)
	}
	session.RefreshToken, session.refreshExpiresAt = token, expires
	return session, nil
}

// Refresh exchanges a refresh token for new tokens. Use of an old token ends the session,
// because it means that somebody else has a copy.
func (s *Service) Refresh(ctx context.Context, token string) (*Session, error) {
	if err := s.Limiter.Check(ctx, refreshIP, audit.RequestFrom(ctx).IP.String()); err != nil {
		return nil, err
	}
	tenantID, ok := secrets.TokenTenant(token)
	if !ok {
		return nil, apperr.Unauthenticated
	}
	now := s.Now()
	var session *Session
	err := s.DB.InTenant(ctx, tenantID, func(q *db.Queries) error {
		found, err := q.FindRefreshToken(ctx, db.FindRefreshTokenParams{TenantID: tenantID, TokenHash: secrets.HashToken(token)})
		if database.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find refresh token: %w", err)
		}
		// Lock the session first and read the token after, so that parallel refreshes run
		// one after another and each sees what the previous one did.
		locked, err := q.LockSession(ctx, db.LockSessionParams{TenantID: tenantID, ID: found.SessionID})
		if err != nil {
			return fmt.Errorf("lock session: %w", err)
		}
		current, err := q.GetRefreshToken(ctx, db.GetRefreshTokenParams{TenantID: tenantID, ID: found.ID})
		if err != nil {
			return fmt.Errorf("read refresh token: %w", err)
		}
		if locked.RevokedAt != nil || !now.Before(locked.ExpiresAt) || !now.Before(current.ExpiresAt) {
			return nil
		}
		who := identity{tenantID: tenantID, userID: locked.UserID, sessionID: locked.ID}
		if current.UsedAt != nil && now.Sub(*current.UsedAt) > refreshLeeway {
			if _, err := q.RevokeSession(ctx, db.RevokeSessionParams{
				TenantID: tenantID, ID: locked.ID, UserID: locked.UserID, Now: now, Reason: "refresh_token_reuse",
			}); err != nil {
				return fmt.Errorf("revoke session: %w", err)
			}
			return s.record(ctx, q, who, "auth.refresh_token_reuse")
		}
		principal, next, err := s.load(ctx, q, who, now)
		if err != nil {
			return err
		}
		session, err = s.issueWithRefresh(ctx, q, who, principal.ClientType, next, now, locked.ExpiresAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	// Returned after the commit, so that a revocation above is kept.
	if session == nil {
		return nil, apperr.Unauthenticated
	}
	return session, nil
}

// Authenticate checks an access token and loads the user behind it. Suspension, role
// changes and revocation therefore take effect on the next request.
func (s *Service) Authenticate(ctx context.Context, token string) (*rbac.Principal, NextStep, error) {
	now := s.Now()
	who, err := s.Tokens.parse(token, now)
	if err != nil {
		return nil, "", err
	}
	var principal *rbac.Principal
	var next NextStep
	err = s.DB.InTenant(ctx, who.tenantID, func(q *db.Queries) (err error) {
		principal, next, err = s.load(ctx, q, who, now)
		return err
	})
	return principal, next, err
}

func (s *Service) load(ctx context.Context, q *db.Queries, who identity, now time.Time) (*rbac.Principal, NextStep, error) {
	row, err := q.GetSessionPrincipal(ctx, db.GetSessionPrincipalParams{
		TenantID: who.tenantID, SessionID: who.sessionID, UserID: who.userID, Now: now,
	})
	if database.IsNotFound(err) {
		return nil, "", apperr.Unauthenticated
	}
	if err != nil {
		return nil, "", fmt.Errorf("load session: %w", err)
	}
	if now.Sub(row.LastSeenAt) > time.Minute {
		if err := q.TouchSession(ctx, db.TouchSessionParams{TenantID: who.tenantID, ID: who.sessionID, Now: now}); err != nil {
			return nil, "", fmt.Errorf("touch session: %w", err)
		}
	}
	principal := &rbac.Principal{
		TenantID: who.tenantID, TenantName: row.TenantName, TenantSlug: row.TenantSlug, UserID: row.UserID,
		DisplayName: row.DisplayName, EmployeeID: row.EmployeeID, SessionID: row.SessionID,
		ClientType: row.ClientType, DeviceID: row.DeviceID,
	}
	if row.DeviceStatus != nil {
		principal.DeviceStatus = *row.DeviceStatus
	}
	if principal.Grants, err = rbac.LoadGrants(ctx, q, who.tenantID, who.userID); err != nil {
		return nil, "", err
	}
	switch {
	case row.MfaVerifiedAt != nil:
		return principal, StepDone, nil
	case row.HasMfa:
		return principal, StepMFA, nil
	case principal.Grants.RequiresMFA():
		return principal, StepMFAEnroll, nil
	}
	return principal, StepDone, nil
}

// Logout ends the current session.
func (s *Service) Logout(ctx context.Context, p *rbac.Principal) error {
	return s.RevokeOwnSession(ctx, p, p.SessionID)
}

// RevokeOwnSession ends one of the user's own sessions.
func (s *Service) RevokeOwnSession(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		n, err := q.RevokeSession(ctx, db.RevokeSessionParams{TenantID: p.TenantID, ID: id, UserID: p.UserID, Now: s.Now(), Reason: "user"})
		if err != nil {
			return fmt.Errorf("revoke session: %w", err)
		}
		if n == 0 {
			return apperr.NotFound
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "auth.session_revoked", ResourceType: "session", ResourceID: id,
		})
	})
}

// Sessions lists the user's own live sessions.
func (s *Service) Sessions(ctx context.Context, p *rbac.Principal) (rows []db.ListLiveSessionsRow, err error) {
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		rows, err = q.ListLiveSessions(ctx, db.ListLiveSessionsParams{TenantID: p.TenantID, UserID: p.UserID, Now: s.Now()})
		return err
	})
	return rows, err
}

func (s *Service) record(ctx context.Context, q *db.Queries, who identity, action string) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: who.tenantID, UserID: who.userID, Action: action, ResourceType: "session", ResourceID: who.sessionID,
	})
}
