// Package document takes identity documents from upload to review and deletion. Each file
// waits in quarantine until the worker has checked it. See ADR-0007.
package document

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/tenant"
)

const (
	maxFileSize = 10 << 20
	// uploadLink is how long a browser has to start sending the file.
	uploadLink = 10 * time.Minute
	// viewLink is how long a reviewer has to load the file. It is not stored anywhere.
	viewLink = time.Minute
	// abandonedAfter is when a file goes that never became part of a visitor's record.
	abandonedAfter = 24 * time.Hour
	// maxPerContact limits how many files one verified contact can send.
	maxPerContact = 10
)

var publicUploadIP = ratelimit.Rule{Name: "document-upload-ip", Limit: 30, Window: time.Hour}

// Statuses of the file, as in the scan_status column.
const (
	awaitingUpload = "awaiting_upload"
	quarantined    = "quarantined"
	clean          = "clean"
	infected       = "infected"
	failed         = "failed"
)

// Decisions, as in the review_status column.
const (
	pending  = "pending"
	verified = "verified"
	rejected = "rejected"
)

var kinds = []string{"driving_licence", "passport", "voter_id", "pan", "aadhaar_masked", "company_id", "other"}

// signatures are the first bytes of each type of file that we accept.
var signatures = map[string][]byte{
	"application/pdf": []byte("%PDF-"),
	"image/jpeg":      {0xFF, 0xD8, 0xFF},
	"image/png":       {0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'},
}

var (
	errMissing      = apperr.Conflict("UPLOAD_MISSING", "The file did not arrive. Upload it again.")
	errWrongFile    = apperr.New(http.StatusUnprocessableEntity, "WRONG_FILE", "This is not a complete PDF, JPEG or PNG file. Choose another file.")
	errNotReady     = apperr.Conflict("DOCUMENT_NOT_READY", "This file has not passed its safety check, so it cannot be opened or reviewed.")
	errGone         = apperr.Conflict("DOCUMENT_DELETED", "This file has been deleted.")
	errReplaced     = apperr.Conflict("DOCUMENT_REPLACED", "A newer version of this document has arrived. Review that one.")
	errReviewed     = apperr.Conflict("ALREADY_REVIEWED", "This document has already been reviewed.")
	errTooMany      = apperr.New(http.StatusTooManyRequests, "TOO_MANY_DOCUMENTS", "You have uploaded too many files. Verify your contact again to continue.")
	errTooManyToday = apperr.New(http.StatusTooManyRequests, "TOO_MANY_DOCUMENTS", "You have uploaded too many files today. Bring your document to reception.")
	errNotReplaced  = apperr.Problems{"replaces": "The earlier document was not found."}.Err()
)

// Service serves uploads and reviews.
type Service struct {
	DB       *database.DB
	Box      *secrets.Box
	Store    *storage.Store
	Limiter  *ratelimit.Limiter
	Tenants  *tenant.Service
	Contacts *contact.Service
	Now      func() time.Time
}

// owner is who a new document belongs to: a visitor in the register, or a contact that a
// visitor verified online.
type owner struct {
	visitorID   *uuid.UUID
	challengeID *uuid.UUID
	userID      *uuid.UUID
}

func (o owner) owns(d db.VisitorDocument) bool {
	if o.visitorID != nil {
		return d.VisitorID != nil && *d.VisitorID == *o.visitorID
	}
	return o.challengeID != nil && d.ContactChallengeID != nil && *d.ContactChallengeID == *o.challengeID
}

// File is what the browser announces before it sends a file.
type File struct {
	DocumentType string     `json:"document_type"`
	MimeType     string     `json:"mime_type"`
	Size         int64      `json:"file_size_bytes"`
	Replaces     *uuid.UUID `json:"replaces"`
}

// Check refuses anything that is not an identity document in an accepted format.
func (f File) Check() error {
	problems := apperr.Problems{}
	problems.Check(slices.Contains(kinds, f.DocumentType), "document_type", "Choose a type of document.")
	_, known := signatures[f.MimeType]
	problems.Check(known, "mime_type", "Choose a PDF, JPEG or PNG file.")
	problems.Check(f.Size > 0, "file_size_bytes", "This file is empty.")
	problems.Check(f.Size <= maxFileSize, "file_size_bytes", "Choose a file of at most 10 MB.")
	return problems.Err()
}

// Started tells the browser where to send the file.
type Started struct {
	ID      uuid.UUID      `json:"id"`
	Version int32          `json:"version"`
	Upload  storage.Upload `json:"upload"`
}

func quarantineKey(tenantID, id uuid.UUID) string {
	return fmt.Sprintf("tenant/%s/quarantine/%s", tenantID, id)
}

func finalKey(d db.VisitorDocument) string {
	return fmt.Sprintf("tenant/%s/visitor-documents/%s/%d", d.TenantID, d.DocumentGroupID, d.Version)
}

// start records a document that is about to be uploaded, and allows the upload.
func (s *Service) start(ctx context.Context, q *db.Queries, tenantID uuid.UUID, by owner, f File) (Started, error) {
	id := uuid.New()
	params := db.InsertDocumentParams{
		ID: id, TenantID: tenantID, VisitorID: by.visitorID, ContactChallengeID: by.challengeID, UploadedBy: by.userID,
		DocumentGroupID: uuid.New(), Version: 1, DocumentType: f.DocumentType, ObjectKey: quarantineKey(tenantID, id),
		MimeType: f.MimeType, FileSizeBytes: f.Size, Now: s.Now(),
	}
	if f.Replaces != nil {
		old, err := q.LockDocument(ctx, db.LockDocumentParams{TenantID: tenantID, ID: *f.Replaces})
		if database.IsNotFound(err) || err == nil && !by.owns(old) {
			return Started{}, errNotReplaced
		}
		if err != nil {
			return Started{}, fmt.Errorf("lock earlier document: %w", err)
		}
		params.DocumentGroupID = old.DocumentGroupID
		if params.Version, err = q.NextDocumentVersion(ctx, db.NextDocumentVersionParams{TenantID: tenantID, DocumentGroupID: old.DocumentGroupID}); err != nil {
			return Started{}, fmt.Errorf("next version: %w", err)
		}
	}
	err := q.InsertDocument(ctx, params)
	if database.IsUniqueViolation(err, "visitor_documents_tenant_id_document_group_id_version_key") {
		return Started{}, apperr.Conflict("DOCUMENT_REPLACED", "Somebody else is uploading a newer version of this document.")
	}
	if err != nil {
		return Started{}, fmt.Errorf("insert document: %w", err)
	}
	// Whatever happens next, somebody looks at this file again tomorrow.
	if err := outbox.Add(ctx, q, s.Box, expiry(tenantID, id, s.Now().Add(abandonedAfter))); err != nil {
		return Started{}, err
	}
	upload, err := s.Store.PresignUpload(ctx, params.ObjectKey, f.MimeType, f.Size, uploadLink)
	return Started{ID: id, Version: params.Version, Upload: upload}, err
}

type received struct {
	sum  []byte
	good bool
}

// inspect reads an uploaded file and compares it with what was announced.
func (s *Service) inspect(ctx context.Context, d db.VisitorDocument) (received, error) {
	body, err := s.Store.Get(ctx, d.ObjectKey)
	if errors.Is(err, storage.ErrNotFound) {
		return received{}, errMissing
	}
	if err != nil {
		return received{}, err
	}
	defer body.Close() //nolint:errcheck // Only read from.
	signature := signatures[d.MimeType]
	head := make([]byte, len(signature))
	n, err := io.ReadFull(body, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return received{}, fmt.Errorf("read upload: %w", err)
	}
	hash := sha256.New()
	hash.Write(head[:n])
	rest, err := io.Copy(hash, io.LimitReader(body, maxFileSize+1))
	if err != nil {
		return received{}, fmt.Errorf("read upload: %w", err)
	}
	return received{sum: hash.Sum(nil), good: int64(n)+rest == d.FileSizeBytes && bytes.Equal(head, signature)}, nil
}

// complete takes a file into quarantine after the browser has sent it. Repeating the
// request is harmless.
func (s *Service) complete(ctx context.Context, d db.VisitorDocument, by owner) (string, error) {
	if d.ScanStatus != awaitingUpload || d.DeletedAt != nil {
		return d.ScanStatus, nil
	}
	got, err := s.inspect(ctx, d)
	if err != nil {
		return "", err
	}
	now := s.Now()
	params := db.FinishDocumentUploadParams{TenantID: d.TenantID, ID: d.ID, ScanStatus: quarantined, ChecksumSha256: got.sum, Now: now}
	next := outbox.Event{TenantID: d.TenantID, Type: EventCheck, Payload: payload{DocumentID: d.ID}, MaxAttempts: checkAttempts}
	if !got.good {
		params.ScanStatus, params.DeletedAt = failed, &now
		next = storage.Discard(d.TenantID, d.ObjectKey)
	}
	entry := audit.Event{
		TenantID: d.TenantID, Visitor: by.userID == nil, Action: "visitor.document.uploaded", ResourceType: "visitor_document", ResourceID: d.ID,
		After: map[string]any{"document_type": d.DocumentType, "version": d.Version, "accepted": got.good},
	}
	if by.userID != nil {
		entry.UserID = *by.userID
	}
	err = s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		n, err := q.FinishDocumentUpload(ctx, params)
		if err != nil {
			return fmt.Errorf("finish upload: %w", err)
		}
		if n == 0 {
			return nil // The same request ran twice, and the other one was first.
		}
		if err := outbox.Add(ctx, q, s.Box, next); err != nil {
			return err
		}
		if got.good && by.visitorID != nil {
			if err := attach(ctx, q, d, now); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, entry)
	})
	if err != nil {
		return "", err
	}
	if !got.good {
		return "", errWrongFile
	}
	return quarantined, nil
}

// attach adds a new document to the visits of its visitor that are still ahead. Where an
// earlier one was rejected, reception looks again.
func attach(ctx context.Context, q *db.Queries, d db.VisitorDocument, now time.Time) error {
	people, err := q.AttachToOpenBookings(ctx, db.AttachToOpenBookingsParams{TenantID: d.TenantID, VisitorID: *d.VisitorID, DocumentID: d.ID, Now: now})
	if err != nil {
		return fmt.Errorf("attach to bookings: %w", err)
	}
	if len(people) == 0 {
		return nil
	}
	if err := q.ReopenIdentityReview(ctx, db.ReopenIdentityReviewParams{TenantID: d.TenantID, Ids: people}); err != nil {
		return fmt.Errorf("reopen review: %w", err)
	}
	if err := q.KeepDocumentsUntilVisit(ctx, db.KeepDocumentsUntilVisitParams{TenantID: d.TenantID, DocumentID: &d.ID}); err != nil {
		return fmt.Errorf("extend retention: %w", err)
	}
	return nil
}

// StartByVisitor allows the upload of a document by somebody who holds the link to a
// booking of this visitor.
func (s *Service) StartByVisitor(ctx context.Context, q *db.Queries, tenantID, visitorID uuid.UUID, f File) (Started, error) {
	n, err := q.CountVisitorUploads(ctx, db.CountVisitorUploadsParams{TenantID: tenantID, VisitorID: visitorID, Since: s.Now().Add(-24 * time.Hour)})
	if err != nil {
		return Started{}, fmt.Errorf("count documents: %w", err)
	}
	if n >= maxPerContact {
		return Started{}, errTooManyToday
	}
	return s.start(ctx, q, tenantID, owner{visitorID: &visitorID}, f)
}

// CompleteByVisitor is told that such an upload has finished.
func (s *Service) CompleteByVisitor(ctx context.Context, tenantID, visitorID, id uuid.UUID) (string, error) {
	by := owner{visitorID: &visitorID}
	var d db.VisitorDocument
	err := s.DB.InTenant(ctx, tenantID, func(q *db.Queries) (err error) {
		d, err = q.GetDocument(ctx, db.GetDocumentParams{TenantID: tenantID, ID: id})
		if database.IsNotFound(err) || err == nil && (!by.owns(d) || d.UploadedBy != nil) {
			return apperr.NotFound
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return s.complete(ctx, d, by)
}

// reachable finds a document of a visitor whom the person may reach with a permission.
func reachable(ctx context.Context, q *db.Queries, p *rbac.Principal, permission rbac.Permission, id uuid.UUID) (db.ListDocumentsRow, error) {
	if !p.Grants.CanSomewhere(permission) {
		return db.ListDocumentsRow{}, apperr.Forbidden
	}
	reach := p.Grants.Reach(permission)
	rows, err := q.ListDocuments(ctx, db.ListDocumentsParams{
		TenantID: p.TenantID, ID: &id, PageSize: 1, Everywhere: reach.Everywhere, InLocations: reach.Locations, InCompanies: reach.Companies,
	})
	if err != nil {
		return db.ListDocumentsRow{}, fmt.Errorf("find document: %w", err)
	}
	if len(rows) == 0 {
		return db.ListDocumentsRow{}, apperr.NotFound
	}
	return rows[0], nil
}

func usable(d db.ListDocumentsRow) error {
	if d.ScanStatus != clean {
		return errNotReady
	}
	if d.DeletedAt != nil {
		return errGone
	}
	return nil
}

type opened struct {
	URL       string    `json:"url"`
	MimeType  string    `json:"mime_type"`
	ExpiresAt time.Time `json:"expires_at"`
}

// open gives a link that works for a minute, after writing down who asked for it.
func (s *Service) open(ctx context.Context, p *rbac.Principal, id uuid.UUID) (opened, error) {
	var d db.ListDocumentsRow
	err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) (err error) {
		if d, err = reachable(ctx, q, p, rbac.VisitorDocumentRead, id); err != nil {
			return err
		}
		if err := usable(d); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "visitor.document.viewed", ResourceType: "visitor_document", ResourceID: id,
			After: map[string]any{"version": d.Version},
		})
	})
	if err != nil {
		return opened{}, err
	}
	link, err := s.Store.PresignDownload(ctx, d.ObjectKey, d.MimeType, viewLink)
	return opened{URL: link, MimeType: d.MimeType, ExpiresAt: s.Now().Add(viewLink)}, err
}

const maxReason = 300

// EventIdentityRejected tells a visitor that reception did not accept the document for a visit.
const EventIdentityRejected = "booking.identity_rejected"

// IdentityRejected is the payload of EventIdentityRejected.
type IdentityRejected struct {
	BookingID uuid.UUID `json:"booking_id"`
}

func rejectedEvent(tenantID, bookingID uuid.UUID) outbox.Event {
	return outbox.Event{TenantID: tenantID, Type: EventIdentityRejected, Payload: IdentityRejected{BookingID: bookingID}}
}

// review records a decision. A verified document can still be rejected, for example when it
// turns out to be forged. A rejected one stays rejected: the visitor uploads another.
func (s *Service) review(ctx context.Context, p *rbac.Principal, id uuid.UUID, decision, reason string) error {
	params := db.InsertDocumentReviewParams{TenantID: p.TenantID, DocumentID: id, ReviewerUserID: p.UserID, Decision: decision, Now: s.Now()}
	if decision == rejected {
		problems := apperr.Problems{}
		text := problems.Text("reason", reason, maxReason)
		if err := problems.Err(); err != nil {
			return err
		}
		params.Reason = &text
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		// Two people who decide at the same moment do so one after the other.
		if _, err := q.LockDocument(ctx, db.LockDocumentParams{TenantID: p.TenantID, ID: id}); err != nil && !database.IsNotFound(err) {
			return fmt.Errorf("lock document: %w", err)
		}
		d, err := reachable(ctx, q, p, rbac.VisitorDocumentReview, id)
		if err != nil {
			return err
		}
		if err := usable(d); err != nil {
			return err
		}
		if d.Replaced {
			return errReplaced
		}
		// A document that was verified for an earlier visit is verified again for the next.
		if d.ReviewStatus == rejected || d.ReviewStatus == decision && !d.AwaitsReview {
			return errReviewed
		}
		if err := q.ReviewDocument(ctx, db.ReviewDocumentParams{TenantID: p.TenantID, ID: id, ReviewStatus: decision}); err != nil {
			return fmt.Errorf("review document: %w", err)
		}
		visits, err := q.RecordIdentityReview(ctx, db.RecordIdentityReviewParams{
			TenantID: p.TenantID, DocumentID: id, Decision: decision, Reviewer: p.UserID, Now: params.Now,
		})
		if err != nil {
			return fmt.Errorf("record identity review: %w", err)
		}
		for _, v := range visits {
			if decision == rejected && v.IsPrimary {
				// They can still send another before they come.
				if err := outbox.Add(ctx, q, s.Box, rejectedEvent(p.TenantID, v.BookingID)); err != nil {
					return err
				}
			}
		}
		if err := q.InsertDocumentReview(ctx, params); err != nil {
			return fmt.Errorf("insert review: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "visitor.document." + decision, ResourceType: "visitor_document", ResourceID: id,
			Before: map[string]any{"review_status": d.ReviewStatus}, After: map[string]any{"review_status": decision, "version": d.Version},
		})
	})
}
