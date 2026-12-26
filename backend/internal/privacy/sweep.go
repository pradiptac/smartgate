package privacy

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
)

const (
	// lookEvery is how often the sweeper looks for a tenant that is due.
	lookEvery = 15 * time.Minute
	// sweepEvery is a little less than a day, so that a tenant's sweep stays at about the
	// same hour.
	sweepEvery = 23*time.Hour + 30*time.Minute
	batch      = 50
	// challengeAge is how long the hash of a contact that received a code is kept. The
	// limits on codes look back one day.
	challengeAge = 30 * 24 * time.Hour
	// notificationAge is how long a message stays in the inbox of an employee.
	notificationAge = 90 * 24 * time.Hour
)

// Sweeper deletes what has reached the end of its retention period, once a day for each
// tenant. Several can run at once: they skip each other's rows, and a second look finds
// nothing left to do.
type Sweeper struct {
	DB  *database.DB
	Box *secrets.Box
	Log *slog.Logger
	Now func() time.Time
}

// Run works until the context ends.
func (s *Sweeper) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if err := s.RunOnce(ctx); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "looking for old records failed", "error", err)
		}
		timer.Reset(lookEvery)
	}
}

// RunOnce sweeps every tenant that is due. A failure at one does not stop the others.
func (s *Sweeper) RunOnce(ctx context.Context) error {
	var tenants []uuid.UUID
	err := s.DB.AcrossTenants(ctx, func(q *db.Queries) (err error) {
		tenants, err = q.ListTenantsToClean(ctx, s.Now().Add(-sweepEvery))
		return err
	})
	if err != nil {
		return fmt.Errorf("list tenants: %w", err)
	}
	for _, id := range tenants {
		for _, c := range []struct {
			class string
			clean cleaner
		}{{"challenges", s.challenges}, {"notifications", s.notifications}, {"visitors", s.visitors}} {
			if err := s.record(ctx, id, c.class, c.clean); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				s.Log.ErrorContext(ctx, "deleting old records failed", "tenant_id", id, "data_class", c.class, "error", err)
			}
		}
	}
	return nil
}

// cleaner deletes what is old at one tenant and says how much it was.
type cleaner func(ctx context.Context, tenantID uuid.UUID) (int64, error)

// record keeps a trace of every sweep, also of one that found nothing.
func (s *Sweeper) record(ctx context.Context, tenantID uuid.UUID, class string, clean cleaner) error {
	var job uuid.UUID
	err := s.DB.InTenant(ctx, tenantID, func(q *db.Queries) (err error) {
		now := s.Now()
		job, err = q.StartRetentionJob(ctx, db.StartRetentionJobParams{TenantID: tenantID, DataClass: class, Cutoff: now, Now: now})
		return err
	})
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	n, failure := clean(ctx, tenantID)
	done := db.FinishRetentionJobParams{TenantID: tenantID, ID: job, Status: "completed", DeletedCount: n, Now: s.Now()}
	if failure != nil {
		text := failure.Error()
		done.Status, done.Error = "failed", &text
	}
	// Also when the worker is told to stop, so that the rest is not put off for a day.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.DB.InTenant(ctx, tenantID, func(q *db.Queries) error { return q.FinishRetentionJob(ctx, done) }); err != nil {
		return fmt.Errorf("finish: %w", err)
	}
	if failure == nil && n > 0 {
		s.Log.InfoContext(ctx, "deleted old records", "tenant_id", tenantID, "data_class", class, "count", n)
	}
	return failure
}

func (s *Sweeper) visitors(ctx context.Context, tenantID uuid.UUID) (total int64, err error) {
	for {
		var ids []uuid.UUID
		err := s.DB.InTenant(ctx, tenantID, func(q *db.Queries) (err error) {
			now := s.Now()
			ids, err = q.LockVisitorsToForget(ctx, db.LockVisitorsToForgetParams{TenantID: tenantID, Now: now, BatchSize: batch})
			if err != nil {
				return fmt.Errorf("find visitors: %w", err)
			}
			for _, id := range ids {
				if err := forget(ctx, q, s.Box, now, audit.Event{TenantID: tenantID, ResourceID: id}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += int64(len(ids))
		if len(ids) < batch {
			return total, nil
		}
	}
}

func (s *Sweeper) challenges(ctx context.Context, tenantID uuid.UUID) (n int64, err error) {
	err = s.DB.InTenant(ctx, tenantID, func(q *db.Queries) (err error) {
		n, err = q.DeleteOldChallenges(ctx, db.DeleteOldChallengesParams{TenantID: tenantID, Before: s.Now().Add(-challengeAge)})
		return err
	})
	return n, err
}

func (s *Sweeper) notifications(ctx context.Context, tenantID uuid.UUID) (n int64, err error) {
	err = s.DB.InTenant(ctx, tenantID, func(q *db.Queries) (err error) {
		n, err = q.DeleteOldNotifications(ctx, db.DeleteOldNotificationsParams{TenantID: tenantID, Before: s.Now().Add(-notificationAge)})
		return err
	})
	return n, err
}
