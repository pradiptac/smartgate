// Package outbox hands work from a committed transaction to the worker.
package outbox

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/metrics"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

// Event is work to do after the current transaction commits.
type Event struct {
	TenantID uuid.UUID
	Type     string
	// Payload must hold no secret and no contact details.
	Payload any
	// Secret is encrypted, and erased once the event is finished. See ADR-0005.
	Secret any
	// ExpiresAt is when the work becomes pointless. Zero means never.
	ExpiresAt time.Time
	// NotBefore delays the work. Zero means at once.
	NotBefore time.Time
	// MaxAttempts is how often to try. Zero means 8 times, which takes some minutes.
	MaxAttempts int32
}

const defaultAttempts = 8

// Add writes an event in the caller's transaction.
func Add(ctx context.Context, q *db.Queries, box *secrets.Box, e Event) error {
	id := uuid.New()
	params := db.InsertOutboxEventParams{ID: id, TenantID: e.TenantID, EventType: e.Type, MaxAttempts: cmp.Or(e.MaxAttempts, defaultAttempts)}
	if !e.NotBefore.IsZero() {
		params.AvailableAt = &e.NotBefore
	}
	if !e.ExpiresAt.IsZero() {
		params.ExpiresAt = &e.ExpiresAt
	}
	payload := e.Payload
	if payload == nil {
		payload = struct{}{}
	}
	var err error
	if params.Payload, err = json.Marshal(payload); err != nil {
		return fmt.Errorf("encode outbox payload: %w", err)
	}
	if e.Secret != nil {
		plaintext, err := json.Marshal(e.Secret)
		if err != nil {
			return fmt.Errorf("encode outbox secret: %w", err)
		}
		params.SecretCiphertext = box.Seal(plaintext, e.TenantID, secretContext(id))
	}
	if err := q.InsertOutboxEvent(ctx, params); err != nil {
		return fmt.Errorf("add outbox event: %w", err)
	}
	return nil
}

func secretContext(id uuid.UUID) string { return "outbox:" + id.String() }

// Delivery is a claimed event with its secret decrypted.
type Delivery struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	Type     string
	Attempt  int32
	// Last is true if a failure now means that nobody tries again.
	Last    bool
	Payload json.RawMessage
	Secret  json.RawMessage
}

// Handler does the work. It may run more than once for an event, because a worker can
// die between doing the work and recording it.
type Handler func(context.Context, Delivery) error

// Permanent marks an error that a retry cannot fix.
func Permanent(err error) error { return permanent{err} }

// IsPermanent tells whether a retry is pointless.
func IsPermanent(err error) bool { return errors.As(err, new(permanent)) }

type permanent struct{ error }

func (p permanent) Unwrap() error { return p.error }

// Worker claims and runs the types of event that it has a handler for. Slow work gets a
// worker of its own, so that no sign-in code waits behind it.
type Worker struct {
	DB       *database.DB
	Box      *secrets.Box
	Handlers map[string]Handler
	Log      *slog.Logger
	// Timeout limits one event. Zero means 20 seconds.
	Timeout time.Duration
	// Now is replaced in tests.
	Now func() time.Time
}

const (
	defaultTimeout = 20 * time.Second
	maxBackoff     = 30 * time.Minute
	// A batch must end before its lease does, or another worker takes the same events.
	lease       = 10 * time.Minute
	batchTime   = 400 * time.Second
	eventsAtMax = 20
)

func (w *Worker) timeout() time.Duration { return cmp.Or(w.Timeout, defaultTimeout) }

func (w *Worker) batchSize() int { return max(1, min(eventsAtMax, int(batchTime/w.timeout()))) }

// Run works until the context ends.
func (w *Worker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		n, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			w.Log.ErrorContext(ctx, "outbox batch failed", "error", err)
		}
		if n == w.batchSize() {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// RunOnce handles one batch and returns its size.
func (w *Worker) RunOnce(ctx context.Context) (int, error) {
	var claimed []db.ClaimOutboxEventsRow
	err := w.DB.AcrossTenants(ctx, func(q *db.Queries) (err error) {
		claimed, err = q.ClaimOutboxEvents(ctx, db.ClaimOutboxEventsParams{
			Now: w.Now(), LeaseUntil: w.Now().Add(lease), BatchSize: int32(w.batchSize()), //nolint:gosec // At most eventsAtMax.
			EventTypes: slices.Sorted(maps.Keys(w.Handlers)),
		})
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("claim: %w", err)
	}
	for _, event := range claimed {
		if ctx.Err() != nil {
			// Shutting down. The rest become due again when their lease ends.
			return len(claimed), nil //nolint:nilerr // A shutdown is not a failure.
		}
		if err := w.process(ctx, event); err != nil {
			w.Log.ErrorContext(ctx, "outbox event not recorded", "event_id", event.ID, "error", err)
		}
	}
	return len(claimed), nil
}

func (w *Worker) process(ctx context.Context, event db.ClaimOutboxEventsRow) error {
	log := w.Log.With("event_id", event.ID, "event_type", event.EventType, "tenant_id", event.TenantID, "attempt", event.Attempts)
	if event.ExpiresAt != nil && !w.Now().Before(*event.ExpiresAt) {
		log.WarnContext(ctx, "outbox event expired")
		metrics.OutboxEvent(event.EventType, "expired", 0)
		return w.finish(ctx, event, "dead", "expired")
	}

	started := time.Now()
	err := w.handle(ctx, event)
	took := time.Since(started)
	// Record the result even if the worker is being stopped right now.
	ctx = context.WithoutCancel(ctx)
	if err == nil {
		log.InfoContext(ctx, "outbox event delivered")
		metrics.OutboxEvent(event.EventType, "delivered", took)
		return w.finish(ctx, event, "delivered", "")
	}
	if IsPermanent(err) || event.Attempts >= event.MaxAttempts {
		log.ErrorContext(ctx, "outbox event is dead", "error", err)
		metrics.OutboxEvent(event.EventType, "dead", took)
		return w.finish(ctx, event, "dead", err.Error())
	}
	log.WarnContext(ctx, "outbox event will be retried", "error", err)
	metrics.OutboxEvent(event.EventType, "retried", took)
	message := err.Error()
	return w.DB.InTenant(ctx, event.TenantID, func(q *db.Queries) error {
		return q.RetryOutboxEvent(ctx, db.RetryOutboxEventParams{
			TenantID: event.TenantID, ID: event.ID, LastError: &message, AvailableAt: w.Now().Add(backoff(event.Attempts)),
		})
	})
}

func (w *Worker) handle(ctx context.Context, event db.ClaimOutboxEventsRow) (err error) {
	ctx, cancel := context.WithTimeout(ctx, w.timeout())
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("handler panicked: %v", r)
		}
	}()
	delivery := Delivery{
		ID: event.ID, TenantID: event.TenantID, Type: event.EventType, Attempt: event.Attempts, Last: event.Attempts >= event.MaxAttempts, Payload: event.Payload,
	}
	if event.SecretCiphertext != nil {
		if delivery.Secret, err = w.Box.Open(event.SecretCiphertext, event.TenantID, secretContext(event.ID)); err != nil {
			return Permanent(err)
		}
	}
	return w.Handlers[event.EventType](ctx, delivery)
}

func (w *Worker) finish(ctx context.Context, event db.ClaimOutboxEventsRow, status, problem string) error {
	params := db.FinishOutboxEventParams{TenantID: event.TenantID, ID: event.ID, Status: status, Now: w.Now()}
	if problem != "" {
		params.LastError = &problem
	}
	return w.DB.InTenant(ctx, event.TenantID, func(q *db.Queries) error { return q.FinishOutboxEvent(ctx, params) })
}

// backoff grows from 5 seconds and is spread out, so that a provider coming back from an
// outage does not get every retry at once.
func backoff(attempt int32) time.Duration {
	delay := min(5*time.Second<<min(attempt-1, 16), maxBackoff)
	return delay/2 + rand.N(delay/2+1) //nolint:gosec // Jitter needs no secure randomness.
}
