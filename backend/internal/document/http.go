package document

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
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const pageSize = 50

// PublicRoutes serves visitors who have verified a contact.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Method(http.MethodPost, "/public/{tenantSlug}/documents/presign", httpx.Handler(s.publicStart))
	r.Method(http.MethodPost, "/public/{tenantSlug}/documents/{id}/complete", httpx.Handler(s.publicComplete))
	r.Method(http.MethodPost, "/public/{tenantSlug}/documents/{id}/status", httpx.Handler(s.publicStatus))
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/reception/visitors/{id}/documents", httpx.Handler(s.history))
	r.Method(http.MethodPost, "/reception/visitors/{id}/documents", httpx.Handler(s.staffStart))
	r.Method(http.MethodGet, "/reception/documents/pending", httpx.Handler(s.pending))
	r.Method(http.MethodPost, "/reception/documents/{id}/complete", httpx.Handler(s.staffComplete))
	r.Method(http.MethodPost, "/reception/documents/{id}/open", httpx.Handler(s.handleOpen))
	r.Method(http.MethodPost, "/reception/documents/{id}/verify", httpx.Handler(s.handleVerify))
	r.Method(http.MethodPost, "/reception/documents/{id}/reject", httpx.Handler(s.handleReject))
}

type status struct {
	ScanStatus string `json:"scan_status"`
}

// contactOwner finds the verified contact behind a token.
func (s *Service) contactOwner(ctx context.Context, q *db.Queries, tenantID uuid.UUID, token string) (owner, error) {
	id, err := s.Contacts.Identify(ctx, q, tenantID, token)
	return owner{challengeID: &id}, err
}

func (s *Service) publicStart(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		File
		Token string `json:"verification_token"`
	}
	if err := s.Limiter.Check(r.Context(), publicUploadIP, audit.RequestFrom(r.Context()).IP.String()); err != nil {
		return err
	}
	t, err := s.Tenants.Bookable(r)
	if err != nil {
		return err
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.Check(); err != nil {
		return err
	}
	var out Started
	err = s.DB.InTenant(r.Context(), t.ID, func(q *db.Queries) error {
		by, err := s.contactOwner(r.Context(), q, t.ID, in.Token)
		if err != nil {
			return err
		}
		n, err := q.CountContactDocuments(r.Context(), db.CountContactDocumentsParams{TenantID: t.ID, ContactChallengeID: by.challengeID})
		if err != nil {
			return fmt.Errorf("count documents: %w", err)
		}
		if n >= maxPerContact {
			return errTooMany
		}
		out, err = s.start(r.Context(), q, t.ID, by, in.File)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

// ownUpload finds a document that a visitor uploaded, for the visitor who did.
func (s *Service) ownUpload(w http.ResponseWriter, r *http.Request) (d db.VisitorDocument, by owner, err error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return d, by, err
	}
	var in struct {
		Token string `json:"verification_token"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return d, by, err
	}
	var t database.Tenant
	if t, err = s.Tenants.Public(r); err != nil {
		return d, by, err
	}
	err = s.DB.InTenant(r.Context(), t.ID, func(q *db.Queries) error {
		if by, err = s.contactOwner(r.Context(), q, t.ID, in.Token); err != nil {
			return err
		}
		d, err = q.GetDocument(r.Context(), db.GetDocumentParams{TenantID: t.ID, ID: id})
		if database.IsNotFound(err) || err == nil && !by.owns(d) {
			return apperr.NotFound
		}
		return err
	})
	return d, by, err
}

func (s *Service) publicComplete(w http.ResponseWriter, r *http.Request) error {
	d, by, err := s.ownUpload(w, r)
	if err != nil {
		return err
	}
	return s.finish(w, r, d, by)
}

func (s *Service) publicStatus(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.ownUpload(w, r)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, status{d.ScanStatus})
	return nil
}

func (s *Service) finish(w http.ResponseWriter, r *http.Request, d db.VisitorDocument, by owner) error {
	now, err := s.complete(r.Context(), d, by)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, status{now})
	return nil
}

// visitor checks that the person may reach a visitor with a permission.
func visitor(ctx context.Context, q *db.Queries, p *rbac.Principal, permission rbac.Permission, id uuid.UUID) error {
	if !p.Grants.CanSomewhere(permission) {
		return apperr.Forbidden
	}
	reach := p.Grants.Reach(permission)
	rows, err := q.ListVisitors(ctx, db.ListVisitorsParams{
		TenantID: p.TenantID, ID: &id, Now: time.Now(), PageSize: 1, Everywhere: reach.Everywhere, InLocations: reach.Locations, InCompanies: reach.Companies,
	})
	if err != nil {
		return fmt.Errorf("find visitor: %w", err)
	}
	if len(rows) == 0 {
		return apperr.NotFound
	}
	return nil
}

func (s *Service) staffStart(w http.ResponseWriter, r *http.Request) error {
	visitorID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in File
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.Check(); err != nil {
		return err
	}
	p := rbac.FromContext(r.Context())
	var out Started
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		if err := visitor(r.Context(), q, p, rbac.VisitorUpdate, visitorID); err != nil {
			return err
		}
		out, err = s.start(r.Context(), q, p.TenantID, owner{visitorID: &visitorID, userID: &p.UserID}, in)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Service) staffComplete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := rbac.FromContext(r.Context())
	var d db.VisitorDocument
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		if _, err := reachable(r.Context(), q, p, rbac.VisitorUpdate, id); err != nil {
			return err
		}
		d, err = q.GetDocument(r.Context(), db.GetDocumentParams{TenantID: p.TenantID, ID: id})
		return err
	})
	if err != nil {
		return err
	}
	return s.finish(w, r, d, owner{visitorID: d.VisitorID, userID: &p.UserID})
}

type reviewView struct {
	Decision     string    `json:"decision"`
	Reason       *string   `json:"reason"`
	ReviewerName string    `json:"reviewer_name"`
	CreatedAt    time.Time `json:"created_at"`
}

type documentView struct {
	ID             uuid.UUID    `json:"id"`
	GroupID        uuid.UUID    `json:"group_id"`
	Version        int32        `json:"version"`
	DocumentType   string       `json:"document_type"`
	MimeType       string       `json:"mime_type"`
	FileSizeBytes  int64        `json:"file_size_bytes"`
	ScanStatus     string       `json:"scan_status"`
	ReviewStatus   string       `json:"review_status"`
	Replaced       bool         `json:"replaced"`
	AwaitsReview   bool         `json:"awaits_review"`
	Reviews        []reviewView `json:"reviews"`
	UploadedAt     *time.Time   `json:"uploaded_at"`
	RetentionUntil *time.Time   `json:"retention_until"`
	DeletedAt      *time.Time   `json:"deleted_at"`
	CreatedAt      time.Time    `json:"created_at"`
}

const maxHistory = 200

// history shows every version of a visitor's documents and who decided what, also after
// the files themselves were deleted.
func (s *Service) history(w http.ResponseWriter, r *http.Request) error {
	visitorID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := rbac.FromContext(r.Context())
	items := []documentView{}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		if err := visitor(r.Context(), q, p, rbac.VisitorDocumentRead, visitorID); err != nil {
			return err
		}
		rows, err := q.ListDocuments(r.Context(), db.ListDocumentsParams{TenantID: p.TenantID, VisitorID: &visitorID, Everywhere: true, PageSize: maxHistory})
		if err != nil {
			return fmt.Errorf("list documents: %w", err)
		}
		ids := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			ids[i] = row.ID
		}
		reviews, err := q.ListDocumentReviews(r.Context(), db.ListDocumentReviewsParams{TenantID: p.TenantID, DocumentIds: ids})
		if err != nil {
			return fmt.Errorf("list reviews: %w", err)
		}
		of := map[uuid.UUID][]reviewView{}
		for _, v := range reviews {
			of[v.DocumentID] = append(of[v.DocumentID], reviewView{Decision: v.Decision, Reason: v.Reason, ReviewerName: v.ReviewerName, CreatedAt: v.CreatedAt})
		}
		for _, d := range rows {
			item := documentView{
				ID: d.ID, GroupID: d.DocumentGroupID, Version: d.Version, DocumentType: d.DocumentType, MimeType: d.MimeType,
				FileSizeBytes: d.FileSizeBytes, ScanStatus: d.ScanStatus, ReviewStatus: d.ReviewStatus, Replaced: d.Replaced,
				AwaitsReview: d.AwaitsReview && !d.Replaced && usable(d) == nil,
				Reviews:      []reviewView{}, UploadedAt: d.UploadedAt, RetentionUntil: d.RetentionUntil, DeletedAt: d.DeletedAt, CreatedAt: d.CreatedAt,
			}
			item.Reviews = append(item.Reviews, of[d.ID]...)
			items = append(items, item)
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]documentView{"items": items})
	return nil
}

type waiting struct {
	ID           uuid.UUID `json:"id"`
	VisitorID    uuid.UUID `json:"visitor_id"`
	VisitorName  string    `json:"visitor_name"`
	Version      int32     `json:"version"`
	DocumentType string    `json:"document_type"`
	MimeType     string    `json:"mime_type"`
	UploadedAt   time.Time `json:"uploaded_at"`
	LocationName *string   `json:"location_name"`
}

func (s *Service) pending(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.VisitorDocumentReview) {
		return apperr.Forbidden
	}
	reach := p.Grants.Reach(rbac.VisitorDocumentReview)
	params := db.ListDocumentsToReviewParams{
		TenantID: p.TenantID, PageSize: pageSize + 1, Everywhere: reach.Everywhere, InLocations: reach.Locations, InCompanies: reach.Companies,
	}
	var err error
	if params.AfterTime, params.AfterID, err = httpx.DecodeTimeCursor(r.URL.Query().Get("cursor")); err != nil {
		return err
	}
	page := httpx.Page[waiting]{Items: []waiting{}}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListDocumentsToReview(r.Context(), params)
		if err != nil {
			return fmt.Errorf("list documents to review: %w", err)
		}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[pageSize-1]
			page.NextCursor = httpx.EncodeCursor(last.UploadedAt.Format(time.RFC3339Nano), last.ID.String())
		}
		for _, row := range rows {
			page.Items = append(page.Items, waiting(row))
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (s *Service) handleOpen(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	out, err := s.open(r.Context(), rbac.FromContext(r.Context()), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleVerify(w http.ResponseWriter, r *http.Request) error {
	return s.decide(w, r, verified, "")
}

func (s *Service) handleReject(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	return s.decide(w, r, rejected, in.Reason)
}

func (s *Service) decide(w http.ResponseWriter, r *http.Request, decision, reason string) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.review(r.Context(), rbac.FromContext(r.Context()), id, decision, reason); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
