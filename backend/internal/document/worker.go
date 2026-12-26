package document

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/malware"
	"github.com/pradiptac/smartgate/backend/internal/metrics"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
)

// Events for the worker.
const (
	EventCheck  = "document.check"
	EventExpire = "document.expire"
)

const (
	// HandlerTimeout is enough to fetch, scan and store the largest file.
	HandlerTimeout = 80 * time.Second
	// checkAttempts keeps trying for about half a day while the scanner is down.
	checkAttempts = 40
	// expireAttempts keeps trying for weeks. A document must not outlive its retention
	// period because the storage service was down for a while.
	expireAttempts = 1000
)

type payload struct {
	DocumentID uuid.UUID `json:"document_id"`
}

func expiry(tenantID, id uuid.UUID, at time.Time) outbox.Event {
	return outbox.Event{TenantID: tenantID, Type: EventExpire, Payload: payload{DocumentID: id}, NotBefore: at, MaxAttempts: expireAttempts}
}

// Expire deletes a document at a time, unless its retention period has been extended by then.
func Expire(ctx context.Context, q *db.Queries, box *secrets.Box, tenantID, id uuid.UUID, at time.Time) error {
	return outbox.Add(ctx, q, box, expiry(tenantID, id, at))
}

// Worker checks and deletes files.
type Worker struct {
	DB      *database.DB
	Box     *secrets.Box
	Store   *storage.Store
	Scanner malware.Scanner
	Log     *slog.Logger
	Now     func() time.Time
}

// Handlers returns what the worker can do.
func (w *Worker) Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{
		EventCheck:           w.check,
		EventExpire:          w.expire,
		storage.EventDiscard: w.Store.HandleDiscard,
	}
}

func (w *Worker) load(ctx context.Context, d outbox.Delivery) (doc db.VisitorDocument, err error) {
	var in payload
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return doc, outbox.Permanent(fmt.Errorf("decode payload: %w", err))
	}
	err = w.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) (err error) {
		doc, err = q.GetDocument(ctx, db.GetDocumentParams{TenantID: d.TenantID, ID: in.DocumentID})
		return err
	})
	if database.IsNotFound(err) {
		return doc, outbox.Permanent(err)
	}
	return doc, err
}

// check scans a file in quarantine. A clean one moves to its final place, which no upload
// link has ever pointed to, so what reviewers see is exactly what was scanned.
func (w *Worker) check(ctx context.Context, d outbox.Delivery) error {
	doc, err := w.load(ctx, d)
	if err != nil {
		return err
	}
	if doc.ScanStatus == quarantined && doc.DeletedAt == nil {
		status, reason, err := w.scan(ctx, doc)
		if err != nil {
			if !d.Last {
				return err
			}
			w.Log.ErrorContext(ctx, "giving up on checking a document", "document_id", doc.ID, "error", err)
			status, reason = failed, "the check could not be completed"
			// Time may have run out, and the visitor must still hear about it.
			ctx = context.WithoutCancel(ctx)
		}
		if err := w.finish(ctx, doc, status, reason); err != nil {
			return err
		}
		if doc, err = w.load(ctx, d); err != nil {
			return err
		}
	}
	if doc.DeletedAt != nil {
		// It may have been deleted while it was being checked.
		return w.Store.Delete(ctx, quarantineKey(doc.TenantID, doc.ID), finalKey(doc))
	}
	return w.Store.Delete(ctx, quarantineKey(doc.TenantID, doc.ID))
}

func (w *Worker) scan(ctx context.Context, doc db.VisitorDocument) (status, reason string, err error) {
	body, err := w.Store.Get(ctx, doc.ObjectKey)
	if errors.Is(err, storage.ErrNotFound) {
		return failed, "the file is missing", nil
	}
	if err != nil {
		return "", "", err
	}
	defer body.Close() //nolint:errcheck // Only read from.
	content, err := io.ReadAll(io.LimitReader(body, maxFileSize+1))
	if err != nil {
		return "", "", fmt.Errorf("read file: %w", err)
	}
	// The upload link still works for some minutes, so the file may have been replaced
	// since its type was checked.
	if sum := sha256.Sum256(content); !bytes.Equal(sum[:], doc.ChecksumSha256) {
		return failed, "the file changed after the upload", nil
	}
	found, err := w.Scanner.Scan(ctx, content)
	metrics.MalwareScan(found, err)
	if err != nil {
		return "", "", err
	}
	if found != "" {
		return infected, found, nil
	}
	return clean, "", w.Store.Put(ctx, finalKey(doc), doc.MimeType, content)
}

func (w *Worker) finish(ctx context.Context, doc db.VisitorDocument, status, reason string) error {
	params := db.FinishDocumentScanParams{TenantID: doc.TenantID, ID: doc.ID, ScanStatus: status, ObjectKey: finalKey(doc)}
	if status != clean {
		now := w.Now()
		params.ObjectKey, params.DeletedAt = doc.ObjectKey, &now
	}
	return w.DB.InTenant(ctx, doc.TenantID, func(q *db.Queries) error {
		n, err := q.FinishDocumentScan(ctx, params)
		if err != nil {
			return fmt.Errorf("record scan: %w", err)
		}
		if n == 0 || status == clean {
			return nil
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: doc.TenantID, Action: "visitor.document.refused", ResourceType: "visitor_document", ResourceID: doc.ID,
			After: map[string]any{"scan_status": status, "reason": reason},
		})
	})
}

// dueForDeletion is when a document has to go: a day after it was started if it never
// became part of a visitor's record, and at the end of its retention period otherwise.
func dueForDeletion(doc db.VisitorDocument) time.Time {
	if doc.VisitorID == nil || doc.RetentionUntil == nil {
		return doc.CreatedAt.Add(abandonedAfter)
	}
	return *doc.RetentionUntil
}

// expire deletes a document whose time has come, or comes back when it will.
func (w *Worker) expire(ctx context.Context, d outbox.Delivery) error {
	doc, err := w.load(ctx, d)
	if err != nil {
		return err
	}
	now := w.Now()
	if due := dueForDeletion(doc); doc.DeletedAt == nil && now.Before(due) {
		if doc.ScanStatus == clean {
			// Whatever is in quarantine now was sent after the check, while the link still worked.
			if err := w.Store.Delete(ctx, quarantineKey(doc.TenantID, doc.ID)); err != nil {
				return err
			}
		}
		return w.DB.InTenant(ctx, doc.TenantID, func(q *db.Queries) error {
			return outbox.Add(ctx, q, w.Box, expiry(doc.TenantID, doc.ID, due))
		})
	}
	// Both places, because an upload link may have been used after the file was checked.
	if err := w.Store.Delete(ctx, quarantineKey(doc.TenantID, doc.ID), finalKey(doc)); err != nil {
		return err
	}
	err = w.DB.InTenant(ctx, doc.TenantID, func(q *db.Queries) error {
		n, err := q.MarkDocumentDeleted(ctx, db.MarkDocumentDeletedParams{TenantID: doc.TenantID, ID: doc.ID, Now: now})
		if err != nil || n == 0 {
			return err
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: doc.TenantID, Action: "visitor.document.deleted", ResourceType: "visitor_document", ResourceID: doc.ID,
			After: map[string]any{"scan_status": doc.ScanStatus, "retention_until": doc.RetentionUntil},
		})
	})
	if err != nil {
		return err
	}
	// Once more: a check that ran at the same time may have stored the file in between. From
	// now on it sees that the document is deleted and cleans up after itself.
	return w.Store.Delete(ctx, finalKey(doc))
}
