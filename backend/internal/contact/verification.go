package contact

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

const (
	codeLifetime         = 10 * time.Minute
	maxCodeAttempts      = 5
	verificationLifetime = 30 * time.Minute
)

// SMS costs money and annoys people, so sending has limits per contact, per client
// address and per tenant.
var (
	sendInterval = ratelimit.Rule{Name: "contact-interval", Limit: 1, Window: 30 * time.Second}
	sendContact  = ratelimit.Rule{Name: "contact-send", Limit: 5, Window: time.Hour}
	sendIP       = ratelimit.Rule{Name: "contact-send-ip", Limit: 30, Window: time.Hour}
	sendTenant   = ratelimit.Rule{Name: "contact-send-tenant", Limit: 2000, Window: time.Hour}
	verifyIP     = ratelimit.Rule{Name: "contact-verify-ip", Limit: 60, Window: time.Hour}
)

// EventChallenge asks the worker to send a code.
const EventChallenge = "contact.challenge"

// ChallengeSecret is the encrypted part of EventChallenge.
type ChallengeSecret struct {
	To   string `json:"to"`
	Code string `json:"code"`
}

// ChallengePayload is the readable part of EventChallenge.
type ChallengePayload struct {
	ContactType Type   `json:"contact_type"`
	TenantName  string `json:"tenant_name"`
}

var (
	errTenant = apperr.New(http.StatusNotFound, "TENANT_NOT_FOUND", "This organization was not found.")
	// One answer for wrong, expired, used up and unknown, so that it reveals nothing.
	errCode = apperr.New(http.StatusUnprocessableEntity, "INVALID_CODE", "The code is wrong or has expired. Check it, or request a new one.")
	// ErrUnverified means the visitor must verify the contact again.
	ErrUnverified = apperr.New(http.StatusUnprocessableEntity, "CONTACT_NOT_VERIFIED", "Verify your mobile number or email again.")
)

// Service sends and checks verification codes.
type Service struct {
	DB      *database.DB
	Box     *secrets.Box
	Limiter *ratelimit.Limiter
	Region  string
	Now     func() time.Time
}

// Challenge is what the visitor needs to enter a code.
type Challenge struct {
	ID          uuid.UUID `json:"challenge_id"`
	ExpiresAt   time.Time `json:"expires_at"`
	ResendAfter time.Time `json:"resend_after"`
}

// Start sends a code to a contact. Earlier codes for the contact stop working.
func (s *Service) Start(ctx context.Context, tenantSlug string, t Type, value string) (Challenge, error) {
	normalized, ok := Normalize(t, value, s.Region)
	if !ok {
		message := "Enter a valid mobile number, with the country code if it is not a local one."
		if t == Email {
			message = "Enter a valid email address."
		}
		return Challenge{}, apperr.Problems{"value": message}.Err()
	}
	request := audit.RequestFrom(ctx)
	if err := s.Limiter.Check(ctx, sendIP, request.IP.String()); err != nil {
		return Challenge{}, err
	}
	tenant, found, err := s.DB.ResolveTenant(ctx, tenantSlug)
	if err != nil {
		return Challenge{}, err
	}
	if !found || tenant.Status != "active" {
		return Challenge{}, errTenant
	}
	hash := s.hash(tenant.ID, t, normalized)
	key := fmt.Sprintf("%x", hash)
	for _, check := range []struct {
		rule ratelimit.Rule
		key  string
	}{{sendInterval, key}, {sendContact, key}, {sendTenant, tenant.ID.String()}} {
		if err := s.Limiter.Check(ctx, check.rule, check.key); err != nil {
			return Challenge{}, err
		}
	}

	now, code := s.Now(), secrets.NewCode()
	challenge := Challenge{ID: uuid.New(), ExpiresAt: now.Add(codeLifetime), ResendAfter: now.Add(sendInterval.Window)}
	err = s.DB.InTenant(ctx, tenant.ID, func(q *db.Queries) error {
		if err := q.SupersedeContactChallenges(ctx, db.SupersedeContactChallengesParams{
			TenantID: tenant.ID, ContactType: string(t), ContactHmac: hash, Now: now,
		}); err != nil {
			return fmt.Errorf("supersede challenges: %w", err)
		}
		if err := q.InsertContactChallenge(ctx, db.InsertContactChallengeParams{
			ID: challenge.ID, TenantID: tenant.ID, ContactType: string(t), ContactHmac: hash,
			CodeHmac: s.codeHash(tenant.ID, challenge.ID, code), MaxAttempts: maxCodeAttempts,
			ExpiresAt: challenge.ExpiresAt, IpAddress: request.Address(),
		}); err != nil {
			return fmt.Errorf("insert challenge: %w", err)
		}
		return outbox.Add(ctx, q, s.Box, outbox.Event{
			TenantID: tenant.ID, Type: EventChallenge, ExpiresAt: challenge.ExpiresAt,
			Payload: ChallengePayload{ContactType: t, TenantName: tenant.Name},
			Secret:  ChallengeSecret{To: normalized, Code: code},
		})
	})
	return challenge, err
}

// Verification proves that a contact was verified. The token works once.
type Verification struct {
	Token     string    `json:"verification_token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Verify checks a code.
func (s *Service) Verify(ctx context.Context, tenantSlug string, challengeID uuid.UUID, code string) (Verification, error) {
	if err := s.Limiter.Check(ctx, verifyIP, audit.RequestFrom(ctx).IP.String()); err != nil {
		return Verification{}, err
	}
	tenant, found, err := s.DB.ResolveTenant(ctx, tenantSlug)
	if err != nil {
		return Verification{}, err
	}
	if !found || tenant.Status != "active" {
		return Verification{}, errTenant
	}
	now := s.Now()
	token, hash := secrets.NewToken()
	verification := Verification{Token: token, ExpiresAt: now.Add(verificationLifetime)}
	accepted := false
	err = s.DB.InTenant(ctx, tenant.ID, func(q *db.Queries) error {
		// A wrong code must still commit, because the attempt has to count.
		row, err := q.AttemptContactChallenge(ctx, db.AttemptContactChallengeParams{TenantID: tenant.ID, ID: challengeID, Now: now})
		if database.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("count attempt: %w", err)
		}
		if !secrets.Equal(row.CodeHmac, s.codeHash(tenant.ID, challengeID, code)) {
			return nil
		}
		accepted = true
		return q.VerifyContactChallenge(ctx, db.VerifyContactChallengeParams{
			TenantID: tenant.ID, ID: challengeID, Now: now, TokenHash: hash, TokenExpiresAt: verification.ExpiresAt,
		})
	})
	if err != nil {
		return Verification{}, err
	}
	if !accepted {
		return Verification{}, errCode
	}
	return verification, nil
}

// Identify returns the challenge that a verification token belongs to, without spending the
// token. A visitor uploads documents with it before submitting the booking.
func (s *Service) Identify(ctx context.Context, q *db.Queries, tenantID uuid.UUID, token string) (uuid.UUID, error) {
	id, err := q.FindContactVerification(ctx, db.FindContactVerificationParams{TenantID: tenantID, TokenHash: secrets.HashToken(token), Now: s.Now()})
	if database.IsNotFound(err) {
		return uuid.Nil, ErrUnverified
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find verification: %w", err)
	}
	return id, nil
}

// Use spends a verification token in the caller's transaction. It fails unless the token
// was issued for exactly this contact. Booking submission calls it.
func (s *Service) Use(ctx context.Context, q *db.Queries, tenantID uuid.UUID, t Type, value, token string) error {
	normalized, ok := Normalize(t, value, s.Region)
	if !ok {
		return ErrUnverified
	}
	n, err := q.UseContactVerification(ctx, db.UseContactVerificationParams{
		TenantID: tenantID, ContactType: string(t), ContactHmac: s.hash(tenantID, t, normalized),
		TokenHash: secrets.HashToken(token), Now: s.Now(),
	})
	if err != nil {
		return fmt.Errorf("use verification: %w", err)
	}
	if n != 1 {
		return ErrUnverified
	}
	return nil
}

// Lookup returns the hash that finds a normalized contact without storing it readably.
func (s *Service) Lookup(tenantID uuid.UUID, t Type, normalized string) []byte {
	return s.hash(tenantID, t, normalized)
}

func (s *Service) hash(tenantID uuid.UUID, t Type, normalized string) []byte {
	return s.Box.Lookup(tenantID, "contact:"+string(t), normalized)
}

func (s *Service) codeHash(tenantID, challengeID uuid.UUID, code string) []byte {
	return s.Box.Lookup(tenantID, "contact-code:"+challengeID.String(), code)
}
