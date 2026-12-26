package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/oidc"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

// Sign-in with a company account, only in the web apps (ADR-0019). The provider says who
// somebody is. GatePass still decides who has an account, what they may do, and whether
// they need a second factor here.

const (
	// attemptLifetime is how long somebody has to sign in at the provider.
	attemptLifetime = 10 * time.Minute
	secretContext   = "company-sign-in-secret"
	attemptContext  = "company-sign-in-attempt"
	returnPath      = "/company-sign-in"
	maxCodeLength   = 4096
)

var (
	errNoCompanySignIn = apperr.New(http.StatusNotFound, "NO_COMPANY_SIGN_IN",
		"This organization does not sign in with company accounts. Use your password.")
	errCompanyAttempt = apperr.New(http.StatusUnprocessableEntity, "COMPANY_SIGN_IN_FAILED",
		"The sign-in with your company account was not completed. Start again.")
	errCompanySetup = apperr.New(http.StatusBadGateway, "COMPANY_SIGN_IN_SETUP",
		"Your company's sign-in service does not accept GatePass. Ask your administrator to check the settings.")
	errCompanyUnavailable = apperr.New(http.StatusServiceUnavailable, "COMPANY_SIGN_IN_UNAVAILABLE",
		"Your company's sign-in service cannot be reached now. Try again, or use your password.")
	// The same for every cause, but clearer than errCredentials: whoever reads it has shown
	// that they belong to the company.
	errNoAccount = apperr.New(http.StatusForbidden, "NO_ACCOUNT",
		"Your company account does not open an account here. Ask your administrator.")
)

// attempt travels sealed in a cookie, so that only the browser that began can finish.
type attempt struct {
	Tenant    uuid.UUID `json:"t"`
	State     string    `json:"s"`
	Nonce     string    `json:"n"`
	Verifier  string    `json:"v"`
	ReturnURL string    `json:"r"`
	Expires   time.Time `json:"e"`
}

func (a attempt) provider() oidc.Attempt {
	return oidc.Attempt{State: a.State, Nonce: a.Nonce, Verifier: a.Verifier, RedirectURL: a.ReturnURL}
}

// StartCompany says where the browser goes to sign in, and gives the sealed attempt that
// FinishCompany needs.
func (s *Service) StartCompany(ctx context.Context, slug, app string) (address string, sealed []byte, err error) {
	problems := apperr.Problems{}
	problems.Check(slug != "", "tenant", "Enter your organization's ID.")
	origin, ok := s.WebApps[app]
	problems.Check(ok, "app", "Unknown app.")
	if err := problems.Err(); err != nil {
		return "", nil, err
	}
	if err := s.Limiter.Check(ctx, loginIP, audit.RequestFrom(ctx).IP.String()); err != nil {
		return "", nil, err
	}
	tenant, found, err := s.DB.ResolveTenant(ctx, slug)
	if err != nil {
		return "", nil, err
	}
	if !found || tenant.Status != "active" {
		return "", nil, errNoCompanySignIn
	}
	provider, err := s.provider(ctx, tenant.ID)
	if err != nil {
		return "", nil, err
	}
	a := attempt{Tenant: tenant.ID, ReturnURL: origin + returnPath, Expires: s.Now().Add(attemptLifetime)}
	a.State, _ = secrets.NewToken()
	a.Nonce, _ = secrets.NewToken()
	a.Verifier, _ = secrets.NewToken()
	if address, err = s.Companies.SignInURL(provider, a.provider()); err != nil {
		return "", nil, err
	}
	plain, err := json.Marshal(a)
	if err != nil {
		return "", nil, err
	}
	return address, s.Box.Seal(plain, uuid.Nil, attemptContext), nil
}

func (s *Service) provider(ctx context.Context, tenantID uuid.UUID) (oidc.Provider, error) {
	var row db.GetCompanySignInRow
	err := s.DB.InTenant(ctx, tenantID, func(q *db.Queries) (err error) {
		row, err = q.GetCompanySignIn(ctx, tenantID)
		return err
	})
	if database.IsNotFound(err) {
		return oidc.Provider{}, errNoCompanySignIn
	}
	if err != nil {
		return oidc.Provider{}, fmt.Errorf("find company sign-in: %w", err)
	}
	secret, err := s.Box.Open(row.ClientSecretCiphertext, tenantID, secretContext)
	if err != nil {
		return oidc.Provider{}, fmt.Errorf("open client secret: %w", err)
	}
	return oidc.Provider{Kind: row.Provider, Directory: row.Directory, ClientID: row.ClientID, ClientSecret: string(secret)}, nil
}

// FinishCompany opens a session for whoever signed in at the provider.
func (s *Service) FinishCompany(ctx context.Context, sealed []byte, state, code, deviceToken string) (*Session, error) {
	if err := s.Limiter.Check(ctx, loginIP, audit.RequestFrom(ctx).IP.String()); err != nil {
		return nil, err
	}
	var a attempt
	plain, err := s.Box.Open(sealed, uuid.Nil, attemptContext)
	if err != nil || json.Unmarshal(plain, &a) != nil {
		return nil, errCompanyAttempt
	}
	if !s.Now().Before(a.Expires) || !secrets.Equal([]byte(state), []byte(a.State)) || code == "" || len(code) > maxCodeLength {
		return nil, errCompanyAttempt
	}
	// The settings may have changed since the start, and then the new ones count.
	provider, err := s.provider(ctx, a.Tenant)
	if err != nil {
		return nil, err
	}
	account, err := s.Companies.Finish(ctx, provider, a.provider(), code)
	if err != nil {
		return nil, s.companyRefused(ctx, a.Tenant, err)
	}

	var session *Session
	var refused string
	err = s.DB.InTenant(ctx, a.Tenant, func(q *db.Queries) error {
		userID, reason, err := s.findByCompanyAccount(ctx, q, a.Tenant, account)
		if err != nil {
			return err
		}
		if reason != "" {
			refused = reason
			return s.recordRefusal(ctx, q, a.Tenant, userID, reason)
		}
		var who identity
		if session, who, err = s.open(ctx, q, a.Tenant, userID, Web, deviceToken); err != nil {
			return err
		}
		return s.record(ctx, q, who, "auth.company_account_accepted")
	})
	if err != nil {
		return nil, err
	}
	if refused != "" {
		return nil, errNoAccount
	}
	return session, nil
}

// companyRefused turns a failure at the provider into something a person can act on.
func (s *Service) companyRefused(ctx context.Context, tenantID uuid.UUID, cause error) error {
	switch {
	case errors.Is(cause, oidc.ErrOutsider):
		if err := s.DB.InTenant(ctx, tenantID, func(q *db.Queries) error {
			return s.recordRefusal(ctx, q, tenantID, uuid.Nil, "outsider")
		}); err != nil {
			return err
		}
		return errNoAccount
	case errors.Is(cause, oidc.ErrExpired):
		return errCompanyAttempt
	}
	slog.WarnContext(ctx, "company sign-in failed", "tenant_id", tenantID, "error", cause)
	switch {
	case errors.Is(cause, oidc.ErrSetup):
		return errCompanySetup
	case errors.Is(cause, oidc.ErrToken):
		return errCompanyAttempt
	}
	return errCompanyUnavailable
}

func (s *Service) recordRefusal(ctx context.Context, q *db.Queries, tenantID, userID uuid.UUID, reason string) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: tenantID, Action: "auth.login_failed", ResourceType: "user", ResourceID: userID,
		After: map[string]string{"with": "company_account", "reason": reason},
	})
}

// findByCompanyAccount finds the user to whom a company account belongs, or says why nobody
// may come in with it. The first time, the address finds the user. From then on only the
// account itself counts: IT may give the address of somebody who left to somebody new.
func (s *Service) findByCompanyAccount(ctx context.Context, q *db.Queries, tenantID uuid.UUID, account oidc.Account) (userID uuid.UUID, refused string, err error) {
	now := s.Now()
	userID, err = q.FindCompanyAccount(ctx, db.FindCompanyAccountParams{TenantID: tenantID, Issuer: account.Issuer, Subject: account.Subject})
	known := err == nil
	if err != nil && !database.IsNotFound(err) {
		return uuid.Nil, "", fmt.Errorf("find company account: %w", err)
	}
	if !known {
		email, ok := contact.Normalize(contact.Email, account.Email, s.Region)
		if !ok {
			return uuid.Nil, "unknown", nil
		}
		row, err := q.FindLoginUser(ctx, db.FindLoginUserParams{TenantID: tenantID, IdentityType: string(contact.Email), Value: email})
		if database.IsNotFound(err) {
			return uuid.Nil, "unknown", nil
		}
		if err != nil {
			return uuid.Nil, "", fmt.Errorf("find user: %w", err)
		}
		userID = row.ID
	}
	user, err := q.LockAccount(ctx, db.LockAccountParams{TenantID: tenantID, ID: userID})
	if err != nil {
		return uuid.Nil, "", fmt.Errorf("lock account: %w", err)
	}
	switch {
	case user.LockedUntil != nil && now.Before(*user.LockedUntil):
		return userID, "locked", nil
	case user.Status != "active" && user.Status != "invited", !user.EmployeeActive:
		return userID, "inactive", nil
	}
	if !known {
		n, err := q.LinkCompanyAccount(ctx, db.LinkCompanyAccountParams{
			TenantID: tenantID, UserID: userID, Issuer: account.Issuer, Subject: account.Subject, Now: now,
		})
		if err != nil {
			return uuid.Nil, "", fmt.Errorf("link company account: %w", err)
		}
		if n == 0 {
			return userID, "other_account", nil
		}
		if err := s.recordUser(ctx, q, tenantID, userID, "user.company_account_linked"); err != nil {
			return uuid.Nil, "", err
		}
	}
	// The invitation went to an address that the company has now confirmed.
	if user.Status == "invited" {
		if err := q.SetUserStatus(ctx, db.SetUserStatusParams{TenantID: tenantID, ID: userID, Status: "active"}); err != nil {
			return uuid.Nil, "", fmt.Errorf("activate user: %w", err)
		}
		if err := s.recordUser(ctx, q, tenantID, userID, "user.joined"); err != nil {
			return uuid.Nil, "", err
		}
	}
	return userID, "", nil
}

func (s *Service) recordUser(ctx context.Context, q *db.Queries, tenantID, userID uuid.UUID, action string) error {
	return audit.Record(ctx, q, audit.Event{TenantID: tenantID, UserID: userID, Action: action, ResourceType: "user", ResourceID: userID})
}

// CompanySignIn is how a tenant connects its company accounts. The secret is never shown.
type CompanySignIn struct {
	Provider  string    `json:"provider"`
	Directory string    `json:"directory"`
	ClientID  string    `json:"client_id"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CompanySignInChange sets it up. An empty secret keeps the one that is there.
type CompanySignInChange struct {
	Provider     string `json:"provider"`
	Directory    string `json:"directory"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

var domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func (in *CompanySignInChange) check() error {
	in.Directory = strings.ToLower(strings.TrimSpace(in.Directory))
	problems := apperr.Problems{}
	switch in.Provider {
	case oidc.Microsoft:
		id, err := uuid.Parse(in.Directory)
		problems.Check(err == nil && id != uuid.Nil && id.String() == in.Directory, "directory", "Enter the directory (tenant) ID, like 1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed.")
	case oidc.Google:
		problems.Check(len(in.Directory) <= 253 && domainPattern.MatchString(in.Directory), "directory", "Enter the domain of your Google Workspace, like example.com.")
	default:
		problems.Check(false, "provider", "Choose Microsoft or Google.")
	}
	in.ClientID = problems.Text("client_id", in.ClientID, 200)
	in.ClientSecret = strings.TrimSpace(in.ClientSecret)
	problems.Check(len(in.ClientSecret) <= 500, "client_secret", "The secret is too long.")
	return problems.Err()
}

// SetCompanySignIn connects the company accounts of a tenant.
func (s *Service) SetCompanySignIn(ctx context.Context, p *rbac.Principal, in CompanySignInChange) error {
	if err := in.check(); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		before, err := q.GetCompanySignIn(ctx, p.TenantID)
		if err != nil && !database.IsNotFound(err) {
			return fmt.Errorf("find company sign-in: %w", err)
		}
		sealed := before.ClientSecretCiphertext
		if in.ClientSecret != "" {
			sealed = s.Box.Seal([]byte(in.ClientSecret), p.TenantID, secretContext)
		} else if before.Provider != in.Provider || before.Directory != in.Directory || before.ClientID != in.ClientID {
			// A secret belongs to one registration.
			return apperr.Problems{"client_secret": "Enter the client secret."}.Err()
		}
		if err := q.SaveCompanySignIn(ctx, db.SaveCompanySignInParams{
			TenantID: p.TenantID, Provider: in.Provider, Directory: in.Directory, ClientID: in.ClientID, ClientSecretCiphertext: sealed,
		}); err != nil {
			return fmt.Errorf("save company sign-in: %w", err)
		}
		event := audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "settings.company_sign_in_updated", ResourceType: "tenant", ResourceID: p.TenantID,
			After: map[string]any{"provider": in.Provider, "directory": in.Directory, "client_id": in.ClientID, "new_secret": in.ClientSecret != ""},
		}
		if before.Provider != "" {
			event.Before = map[string]any{"provider": before.Provider, "directory": before.Directory, "client_id": before.ClientID}
		}
		return audit.Record(ctx, q, event)
	})
}

// RemoveCompanySignIn ends sign-in with company accounts. People use passwords again.
func (s *Service) RemoveCompanySignIn(ctx context.Context, p *rbac.Principal) error {
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		n, err := q.DeleteCompanySignIn(ctx, p.TenantID)
		if err != nil {
			return fmt.Errorf("delete company sign-in: %w", err)
		}
		if n == 0 {
			return apperr.NotFound
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "settings.company_sign_in_removed", ResourceType: "tenant", ResourceID: p.TenantID,
		})
	})
}

func (s *Service) companySignIn(ctx context.Context, p *rbac.Principal) (*CompanySignIn, error) {
	var row db.GetCompanySignInRow
	err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) (err error) {
		row, err = q.GetCompanySignIn(ctx, p.TenantID)
		return err
	})
	if database.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find company sign-in: %w", err)
	}
	return &CompanySignIn{Provider: row.Provider, Directory: row.Directory, ClientID: row.ClientID, UpdatedAt: row.UpdatedAt}, nil
}
