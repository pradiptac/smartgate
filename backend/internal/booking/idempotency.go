package booking

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

// keyLifetime is how long a repeated request finds the first one.
const keyLifetime = 24 * time.Hour

var errKeyReused = apperr.New(http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "This key was used for another request.")

// once makes a repeated request find the booking of the first one, for example when the
// answer got lost on a bad connection. It returns the ID to use for a new booking, or the
// booking that exists already. The key is optional.
func (s *Service) once(ctx context.Context, q *db.Queries, r *http.Request, tenantID uuid.UUID, who, operation string, body any) (id uuid.UUID, done bool, err error) {
	id = uuid.New()
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		return id, false, nil
	}
	if len(key) < 8 || len(key) > 200 {
		return id, false, apperr.New(http.StatusBadRequest, "MALFORMED_REQUEST", "The Idempotency-Key must have 8 to 200 characters.")
	}
	content, err := json.Marshal(body)
	if err != nil {
		return id, false, fmt.Errorf("encode request: %w", err)
	}
	hash := sha256.Sum256(content)
	now := s.Now()
	if err := q.DeleteOldIdempotencyKeys(ctx, db.DeleteOldIdempotencyKeysParams{TenantID: tenantID, Now: now}); err != nil {
		return id, false, fmt.Errorf("delete old keys: %w", err)
	}
	_, err = q.ClaimIdempotencyKey(ctx, db.ClaimIdempotencyKeyParams{
		TenantID: tenantID, Actor: who, Key: key, Operation: operation, RequestHash: hash[:], ResourceID: id, ExpiresAt: now.Add(keyLifetime),
	})
	if err == nil {
		return id, false, nil
	}
	if !database.IsNotFound(err) {
		return id, false, fmt.Errorf("claim key: %w", err)
	}
	first, err := q.GetIdempotencyKey(ctx, db.GetIdempotencyKeyParams{TenantID: tenantID, Actor: who, Operation: operation, Key: key})
	if err != nil {
		return id, false, fmt.Errorf("read key: %w", err)
	}
	if !secrets.Equal(first.RequestHash, hash[:]) {
		return id, false, errKeyReused
	}
	return first.ResourceID, true, nil
}
