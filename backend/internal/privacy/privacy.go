// Package privacy deletes personal details that are no longer needed: at the end of their
// retention period, and when an administrator does what a visitor asked for.
package privacy

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

// Service answers administrators.
type Service struct {
	DB       *database.DB
	Box      *secrets.Box
	Visitors *visitor.Service
	Now      func() time.Time
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodDelete, "/admin/visitors/{id}", httpx.Handler(s.handleDelete))
}

// needed says why the details of a visitor cannot go yet.
var needed = map[string]error{
	"inside":     apperr.Conflict("VISITOR_INSIDE", "This person is inside. Delete their details after they have left."),
	"expected":   apperr.Conflict("VISITOR_EXPECTED", "This person has a visit ahead. Cancel it first."),
	"restricted": apperr.Conflict("VISITOR_RESTRICTED", "This person is on the restriction list. Take them off it first."),
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p, ctx := rbac.FromContext(r.Context()), r.Context()
	if !p.Grants.CanSomewhere(rbac.VisitorDelete) {
		return apperr.Forbidden
	}
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		if _, err := q.LockVisitor(ctx, db.LockVisitorParams{TenantID: p.TenantID, ID: id}); err != nil && !database.IsNotFound(err) {
			return fmt.Errorf("lock visitor: %w", err)
		}
		if err := s.Visitors.Find(ctx, q, p, rbac.VisitorDelete, id); err != nil {
			return err
		}
		now := s.Now()
		why, err := q.WhyVisitorIsNeeded(ctx, db.WhyVisitorIsNeededParams{TenantID: p.TenantID, VisitorID: id, Now: now})
		if err != nil {
			return fmt.Errorf("check visitor: %w", err)
		}
		if why != "" {
			return needed[why]
		}
		return forget(ctx, q, s.Box, now, audit.Event{TenantID: p.TenantID, UserID: p.UserID, ResourceID: id})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// forget deletes everything that says who a visitor was. by names the visitor and who acted.
func forget(ctx context.Context, q *db.Queries, box *secrets.Box, now time.Time, by audit.Event) error {
	tenantID, id := by.TenantID, by.ResourceID
	photos, err := q.TakeCurrentPhoto(ctx, db.TakeCurrentPhotoParams{TenantID: tenantID, VisitorID: id})
	if err != nil {
		return fmt.Errorf("delete photograph: %w", err)
	}
	if len(photos) > 0 {
		if err := outbox.Add(ctx, q, box, storage.Discard(tenantID, photos...)); err != nil {
			return err
		}
	}
	documents, err := q.EndDocumentRetention(ctx, db.EndDocumentRetentionParams{TenantID: tenantID, VisitorID: &id, Now: now})
	if err != nil {
		return fmt.Errorf("end retention of documents: %w", err)
	}
	for _, d := range documents {
		if err := document.Expire(ctx, q, box, tenantID, d, now); err != nil {
			return err
		}
	}
	if err := q.ForgetVisitor(ctx, db.ForgetVisitorParams{TenantID: tenantID, ID: id}); err != nil {
		return fmt.Errorf("forget visitor: %w", err)
	}
	by.Action, by.ResourceType = "visitor.details_deleted", "visitor"
	by.After = map[string]any{"documents": len(documents)}
	return audit.Record(ctx, q, by)
}
