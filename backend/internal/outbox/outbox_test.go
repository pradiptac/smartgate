package outbox_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

type fixture struct {
	*testkit.Env
	tenant uuid.UUID
}

func setUp(t *testing.T) fixture {
	e := testkit.New(t)
	f := fixture{Env: e, tenant: e.NewTenant(t, "acme").TenantID}
	_, err := e.Owner.Exec(context.Background(), "DELETE FROM outbox_events") // The invitation.
	testkit.Must(t, err)
	e.Clock.Advance(time.Minute) // Past the database's own clock, which sets when events are due.
	return f
}

func (f fixture) add(t *testing.T, expires time.Time) {
	t.Helper()
	testkit.Must(t, f.App.InTenant(context.Background(), f.tenant, func(q *db.Queries) error {
		return outbox.Add(context.Background(), q, f.Box, outbox.Event{
			TenantID: f.tenant, Type: "test", Payload: map[string]int{"n": 1}, Secret: "hush", ExpiresAt: expires,
		})
	}))
}

func (f fixture) worker(handler outbox.Handler) *outbox.Worker {
	return &outbox.Worker{DB: f.Worker, Box: f.Box, Now: f.Clock.Now, Log: slog.New(slog.DiscardHandler), Handlers: map[string]outbox.Handler{"test": handler}}
}

func (f fixture) want(t *testing.T, status string, attempts int, secretKept bool) {
	t.Helper()
	var gotStatus string
	var gotAttempts int
	var gotSecret bool
	testkit.Must(t, f.Owner.QueryRow(context.Background(), "SELECT status, attempts, secret_ciphertext IS NOT NULL FROM outbox_events").Scan(&gotStatus, &gotAttempts, &gotSecret))
	if gotStatus != status || gotAttempts != attempts || gotSecret != secretKept {
		t.Fatalf("event is %s after %d attempts, secret kept: %v; want %s, %d, %v", gotStatus, gotAttempts, gotSecret, status, attempts, secretKept)
	}
}

func run(t *testing.T, w *outbox.Worker) {
	t.Helper()
	_, err := w.RunOnce(context.Background())
	testkit.Must(t, err)
}

func TestDeliveredEventLosesItsSecret(t *testing.T) {
	t.Parallel()
	f := setUp(t)
	f.add(t, time.Time{})
	w := f.worker(func(_ context.Context, d outbox.Delivery) error {
		var secret string
		if err := json.Unmarshal(d.Secret, &secret); err != nil || secret != "hush" || d.TenantID != f.tenant {
			t.Errorf("got %q for %s, %v", secret, d.TenantID, err)
		}
		return nil
	})
	run(t, w)
	f.want(t, "delivered", 1, false)
}

func TestFailuresAreRetriedUntilTheLimit(t *testing.T) {
	t.Parallel()
	f := setUp(t)
	f.add(t, time.Time{})
	w := f.worker(func(context.Context, outbox.Delivery) error { return errors.New("provider is down") })
	run(t, w)
	f.want(t, "pending", 1, true)
	run(t, w)
	f.want(t, "pending", 1, true) // Not due yet.
	for range 7 {
		f.Clock.Advance(time.Hour)
		run(t, w)
	}
	f.want(t, "dead", 8, false)
}

func TestPermanentFailurePanicAndExpiry(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		handler  outbox.Handler
		advance  time.Duration
		status   string
		attempts int
	}{
		"permanent": {func(context.Context, outbox.Delivery) error { return outbox.Permanent(errors.New("bad number")) }, 0, "dead", 1},
		"panic":     {func(context.Context, outbox.Delivery) error { panic("bug") }, 0, "pending", 1},
		"expired":   {func(context.Context, outbox.Delivery) error { t.Error("an expired code was sent"); return nil }, time.Hour, "dead", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setUp(t)
			f.add(t, f.Clock.Now().Add(10*time.Minute))
			f.Clock.Advance(test.advance)
			run(t, f.worker(test.handler))
			f.want(t, test.status, test.attempts, test.status == "pending")
		})
	}
}

func TestEventOfADeadWorkerIsPickedUp(t *testing.T) {
	t.Parallel()
	f := setUp(t)
	f.add(t, time.Time{})
	// A worker claims the event and dies before recording a result.
	testkit.Must(t, f.Worker.AcrossTenants(context.Background(), func(q *db.Queries) error {
		_, err := q.ClaimOutboxEvents(context.Background(), db.ClaimOutboxEventsParams{Now: f.Clock.Now(), LeaseUntil: f.Clock.Now().Add(10 * time.Minute), BatchSize: 1, EventTypes: []string{"test"}})
		return err
	}))
	w := f.worker(func(context.Context, outbox.Delivery) error { return nil })
	run(t, w)
	f.want(t, "pending", 1, true)
	f.Clock.Advance(11 * time.Minute)
	run(t, w)
	f.want(t, "delivered", 2, false)
}

func TestWorkersDoNotShareEvents(t *testing.T) {
	t.Parallel()
	f := setUp(t)
	const events = 100
	for range events {
		f.add(t, time.Time{})
	}
	var handled atomic.Int32
	w := f.worker(func(context.Context, outbox.Delivery) error { handled.Add(1); return nil })
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			for {
				n, err := w.RunOnce(context.Background())
				if err != nil {
					t.Error(err)
				}
				if n == 0 {
					return
				}
			}
		})
	}
	wg.Wait()
	if handled.Load() != events {
		t.Errorf("%d events handled, want %d", handled.Load(), events)
	}
}
