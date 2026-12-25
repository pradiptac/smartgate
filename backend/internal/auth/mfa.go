package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

var (
	errMFAEnrolled = apperr.Conflict("MFA_ALREADY_SET_UP", "Two-step verification is already set up. Ask an administrator to reset it.")
	errMFACode     = apperr.New(http.StatusUnprocessableEntity, "INVALID_CODE", "The code is wrong or was already used. Enter the current code from your authenticator app.")
)

// Enrollment is what an authenticator app needs.
type Enrollment struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauth_url"`
}

// EnrollMFA creates a secret. It counts only after VerifyMFA confirms a code from it.
func (s *Service) EnrollMFA(ctx context.Context, p *rbac.Principal) (Enrollment, error) {
	secret := secrets.NewTOTPSecret()
	err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		n, err := q.ReplaceUnconfirmedMFAFactor(ctx, db.ReplaceUnconfirmedMFAFactorParams{
			TenantID: p.TenantID, UserID: p.UserID, SecretCiphertext: s.Box.Seal(secret, p.TenantID, mfaContext(p)),
		})
		if err != nil {
			return fmt.Errorf("store factor: %w", err)
		}
		if n == 0 {
			return errMFAEnrolled
		}
		return nil
	})
	if err != nil {
		return Enrollment{}, err
	}
	return Enrollment{
		Secret:     secrets.EncodeTOTPSecret(secret),
		OTPAuthURL: secrets.TOTPURL(secret, "GatePass", p.DisplayName+" ("+p.TenantSlug+")"),
	}, nil
}

// VerifyMFA checks a code, confirms a new factor if need be, and completes the sign-in.
func (s *Service) VerifyMFA(ctx context.Context, p *rbac.Principal, code string) (*Session, error) {
	if err := s.Limiter.Check(ctx, mfaUser, p.UserID.String()); err != nil {
		return nil, err
	}
	now := s.Now()
	who := identity{tenantID: p.TenantID, userID: p.UserID, sessionID: p.SessionID}
	var session *Session
	err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		factor, err := q.GetMFAFactor(ctx, db.GetMFAFactorParams{TenantID: p.TenantID, UserID: p.UserID})
		if database.IsNotFound(err) {
			return apperr.Conflict("MFA_NOT_SET_UP", "Set up two-step verification first.")
		}
		if err != nil {
			return fmt.Errorf("read factor: %w", err)
		}
		secret, err := s.Box.Open(factor.SecretCiphertext, p.TenantID, mfaContext(p))
		if err != nil {
			return fmt.Errorf("open factor: %w", err)
		}
		step, ok := secrets.MatchTOTP(secret, code, now, factor.LastUsedStep)
		if !ok {
			return nil
		}
		if err := q.AcceptMFACode(ctx, db.AcceptMFACodeParams{TenantID: p.TenantID, ID: factor.ID, Step: step, Now: now}); err != nil {
			return fmt.Errorf("accept code: %w", err)
		}
		if factor.ConfirmedAt == nil {
			if err := audit.Record(ctx, q, audit.Event{
				TenantID: p.TenantID, UserID: p.UserID, Action: "auth.mfa_enrolled", ResourceType: "user", ResourceID: p.UserID,
			}); err != nil {
				return err
			}
		}
		if err := q.CompleteMFA(ctx, db.CompleteMFAParams{TenantID: p.TenantID, ID: p.SessionID, Now: now}); err != nil {
			return fmt.Errorf("complete sign-in: %w", err)
		}
		session, err = s.activate(ctx, q, who, p.ClientType, now, now.Add(lifetimes[p.ClientType].total))
		return err
	})
	if err != nil {
		return nil, err
	}
	if session == nil {
		// Wrong codes count towards the account lock, like wrong passwords.
		if err := s.loginFailed(ctx, p.TenantID, p.UserID, true); !errors.Is(err, errCredentials) {
			return nil, err
		}
		return nil, errMFACode
	}
	return session, nil
}

func mfaContext(p *rbac.Principal) string { return "mfa:" + p.UserID.String() }
