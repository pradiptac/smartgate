// Package dataexport gives a customer a copy of all their records, also after their
// subscription has ended. See ADR-0015.
package dataexport

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
)

const (
	pending = "pending"
	ready   = "ready"
	failed  = "failed"

	zipType = "application/zip"
	// keep is how long a finished copy can be fetched.
	keep = 3 * 24 * time.Hour
	// linkLifetime is enough to start a download, which may then take longer.
	linkLifetime = time.Minute
)

// perDay is for a whole organization. A copy holds everything about everybody.
var perDay = ratelimit.Rule{Name: "data-export", Limit: 3, Window: 24 * time.Hour}

// Service holds what the endpoints need.
type Service struct {
	DB      *database.DB
	Box     *secrets.Box
	Store   *storage.Store
	Limiter *ratelimit.Limiter
	Now     func() time.Time
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/admin/data-exports", httpx.Handler(s.list))
	r.Method(http.MethodPost, "/admin/data-exports", httpx.Handler(s.request))
	r.Method(http.MethodPost, "/admin/data-exports/{id}/link", httpx.Handler(s.link))
}

type item struct {
	ID          uuid.UUID  `json:"id"`
	Status      string     `json:"status"`
	RequestedBy string     `json:"requested_by"`
	Size        *int64     `json:"file_size_bytes"`
	ExpiresAt   *time.Time `json:"expires_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func may(r *http.Request) (*rbac.Principal, error) {
	p := rbac.FromContext(r.Context())
	// Everywhere: a copy cannot leave out places that somebody has no say in.
	return p, p.Require(rbac.TenantExport, rbac.Resource{})
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p, err := may(r)
	if err != nil {
		return err
	}
	page := httpx.Page[item]{Items: []item{}}
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListDataExports(r.Context(), p.TenantID)
		for _, x := range rows {
			page.Items = append(page.Items, item{x.ID, x.Status, x.RequestedBy, x.FileSizeBytes, x.ExpiresAt, x.CreatedAt})
		}
		return err
	}); err != nil {
		return fmt.Errorf("list data exports: %w", err)
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (s *Service) request(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p, err := may(r)
	if err != nil {
		return err
	}
	id := uuid.New()
	if err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		err := q.InsertDataExport(ctx, db.InsertDataExportParams{ID: id, TenantID: p.TenantID, RequestedBy: p.UserID, ObjectKey: objectKey(p.TenantID, id), Now: s.Now()})
		if database.IsUniqueViolation(err, "one_pending_export_per_tenant") {
			return apperr.Conflict("EXPORT_PENDING", "A copy is already being prepared.")
		}
		if err != nil {
			return fmt.Errorf("insert data export: %w", err)
		}
		if err := s.Limiter.Check(ctx, perDay, p.TenantID.String()); err != nil {
			return err
		}
		if err := s.tellOthers(ctx, q, p, id); err != nil {
			return err
		}
		if err := outbox.Add(ctx, q, s.Box, outbox.Event{TenantID: p.TenantID, Type: EventPrepare, Payload: payload{id}, MaxAttempts: prepareAttempts}); err != nil {
			return err
		}
		return s.record(ctx, q, p, id, "data_export.requested")
	}); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]uuid.UUID{"id": id})
	return nil
}

// tellOthers lets the other administrators know, in case an account was taken over.
func (s *Service) tellOthers(ctx context.Context, q *db.Queries, p *rbac.Principal, id uuid.UUID) error {
	watchers, err := q.ListExportWatchers(ctx, p.TenantID)
	if err != nil {
		return fmt.Errorf("list administrators: %w", err)
	}
	for _, userID := range watchers {
		if userID == p.UserID {
			continue
		}
		if err := tell(ctx, q, p.TenantID, userID, id, "data_export_requested", "A copy of all records was requested",
			p.DisplayName+" asked for a copy of all records of your organization. If you did not expect this, talk to them and look at the audit log."); err != nil {
			return err
		}
	}
	return nil
}

func tell(ctx context.Context, q *db.Queries, tenantID, userID, id uuid.UUID, kind, title, body string) error {
	about := "data_export"
	if _, err := q.InsertNotification(ctx, db.InsertNotificationParams{
		ID: uuid.NewSHA1(id, append([]byte(kind), userID[:]...)), TenantID: tenantID, UserID: userID, EventType: kind,
		Title: title, Body: body, ResourceType: &about, ResourceID: id,
	}); err != nil {
		return fmt.Errorf("notify: %w", err)
	}
	return nil
}

// link lets one download begin. It is a new one each time, so that every download is in the log.
func (s *Service) link(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p, err := may(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var address string
	if err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		x, err := q.GetDataExport(ctx, db.GetDataExportParams{TenantID: p.TenantID, ID: id})
		if database.IsNotFound(err) {
			return apperr.NotFound
		}
		if err != nil {
			return fmt.Errorf("find data export: %w", err)
		}
		if x.Status != ready || !s.Now().Before(*x.ExpiresAt) {
			return apperr.Conflict("EXPORT_NOT_READY", "This copy is not available. Prepare a new one.")
		}
		name := fmt.Sprintf("gatepass-%s-%s.zip", p.TenantSlug, x.CreatedAt.Format(time.DateOnly))
		if address, err = s.Store.PresignSave(ctx, x.ObjectKey, zipType, name, linkLifetime); err != nil {
			return err
		}
		return s.record(ctx, q, p, id, "data_export.downloaded")
	}); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": address})
	return nil
}

func (s *Service) record(ctx context.Context, q *db.Queries, p *rbac.Principal, id uuid.UUID, action string) error {
	return audit.Record(ctx, q, audit.Event{TenantID: p.TenantID, UserID: p.UserID, Action: action, ResourceType: "data_export", ResourceID: id})
}

func objectKey(tenantID, id uuid.UUID) string {
	return fmt.Sprintf("tenant/%s/data-exports/%s.zip", tenantID, id)
}
