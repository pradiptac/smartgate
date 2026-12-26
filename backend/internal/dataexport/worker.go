package dataexport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/report"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

// Events for the worker.
const (
	EventPrepare = "data_export.prepare"
	EventExpire  = "data_export.expire"
)

const (
	// HandlerTimeout is enough for some million rows.
	HandlerTimeout  = 6 * time.Minute
	prepareAttempts = 5
	// A copy must not stay because the storage service was down for a while.
	expireAttempts = 1000
	batch          = 2_000
)

type payload struct {
	ID uuid.UUID `json:"id"`
}

// Worker prepares and deletes copies.
type Worker struct {
	DB    *database.DB
	Box   *secrets.Box
	Store *storage.Store
	Log   *slog.Logger
	Now   func() time.Time
}

// Handlers returns what the worker can do.
func (w *Worker) Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{EventPrepare: w.prepare, EventExpire: w.expire}
}

func (w *Worker) load(ctx context.Context, d outbox.Delivery) (x db.GetDataExportRow, err error) {
	var in payload
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return x, outbox.Permanent(fmt.Errorf("decode payload: %w", err))
	}
	err = w.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) (err error) {
		x, err = q.GetDataExport(ctx, db.GetDataExportParams{TenantID: d.TenantID, ID: in.ID})
		return err
	})
	if database.IsNotFound(err) {
		return x, outbox.Permanent(err)
	}
	return x, err
}

func (w *Worker) prepare(ctx context.Context, d outbox.Delivery) error {
	x, err := w.load(ctx, d)
	if err != nil || x.Status != pending {
		return err
	}
	size, err := w.build(ctx, d.TenantID, x)
	if err != nil && !d.Last {
		return err
	}
	// Time may have run out, and whoever waits must still hear about it.
	ctx = context.WithoutCancel(ctx)
	if err != nil {
		w.Log.ErrorContext(ctx, "giving up on a copy of all records", "export_id", x.ID, "error", err)
	}
	return w.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		finish := db.FinishDataExportParams{TenantID: d.TenantID, ID: x.ID, Status: failed}
		kind, title, body := "data_export_failed", "The copy of all records could not be prepared", "Try again later. If it fails again, contact support."
		if err == nil {
			until := w.Now().Add(keep)
			finish.Status, finish.FileSizeBytes, finish.ExpiresAt = ready, &size, &until
			kind, title, body = "data_export_ready", "The copy of all records is ready", "Download it on the plan page within three days. After that it is deleted."
			if err := outbox.Add(ctx, q, w.Box, outbox.Event{TenantID: d.TenantID, Type: EventExpire, Payload: payload{x.ID}, NotBefore: until, MaxAttempts: expireAttempts}); err != nil {
				return err
			}
		}
		if n, err := q.FinishDataExport(ctx, finish); err != nil || n == 0 {
			return err
		}
		return tell(ctx, q, d.TenantID, x.RequestedBy, x.ID, kind, title, body)
	})
}

func (w *Worker) expire(ctx context.Context, d outbox.Delivery) error {
	x, err := w.load(ctx, d)
	if err != nil {
		return err
	}
	if err := w.Store.Delete(ctx, x.ObjectKey); err != nil {
		return err
	}
	return w.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		_, err := q.DropDataExport(ctx, db.DropDataExportParams{TenantID: d.TenantID, ID: x.ID})
		return err
	})
}

// datasets are the files of a copy. ListExportRows knows the same names.
var datasets = []string{
	"companies", "locations", "departments", "gates", "employees", "accounts", "visitors", "restrictions", "consents", "bookings",
	"booking_visitors", "documents", "passes", "visits", "gate_events", "emergency_alerts", "audit_log",
}

const readme = `All records of your organization in GatePass 360, as CSV files for any spreadsheet or database.

Rows refer to each other by ID: visit_id in gate_events.csv is the id in visits.csv.
Times are in UTC. "accounts" are the people who can sign in, "documents" is the list of
identity documents without the files, which reviewers open in the app while they are kept.
Text that a spreadsheet would run as a formula has an apostrophe in front.

These files hold personal data. Keep them safe, and delete them when you no longer need them.
`

// build writes the copy into a temporary file and stores it. It returns the size.
func (w *Worker) build(ctx context.Context, tenantID uuid.UUID, x db.GetDataExportRow) (size int64, err error) {
	file, err := os.CreateTemp("", "gatepass-export-")
	if err != nil {
		return 0, fmt.Errorf("create file: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close(), os.Remove(file.Name())) }()
	archive := zip.NewWriter(file)
	about, err := archive.Create("README.txt")
	if err == nil {
		_, err = io.WriteString(about, readme)
	}
	if err != nil {
		return 0, fmt.Errorf("write file: %w", err)
	}
	for _, name := range datasets {
		if err := w.write(ctx, archive, name, func(after uuid.UUID) (lines []json.RawMessage, last uuid.UUID, err error) {
			err = w.DB.InTenant(ctx, tenantID, func(q *db.Queries) error {
				rows, err := q.ListExportRows(ctx, db.ListExportRowsParams{Dataset: name, TenantID: tenantID, After: after, PageSize: batch})
				for _, row := range rows {
					lines, last = append(lines, json.RawMessage(row.Line)), row.ID
				}
				return err
			})
			return lines, last, err
		}); err != nil {
			return 0, fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := w.write(ctx, archive, "visitor_contacts", func(after uuid.UUID) ([]json.RawMessage, uuid.UUID, error) {
		return w.contacts(ctx, tenantID, after)
	}); err != nil {
		return 0, fmt.Errorf("visitor_contacts: %w", err)
	}
	if err := archive.Close(); err != nil {
		return 0, fmt.Errorf("write file: %w", err)
	}
	if size, err = file.Seek(0, io.SeekCurrent); err != nil {
		return 0, fmt.Errorf("read file: %w", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0, fmt.Errorf("read file: %w", err)
	}
	return size, w.Store.PutFile(ctx, x.ObjectKey, zipType, file, size)
}

// contacts are encrypted in the database.
func (w *Worker) contacts(ctx context.Context, tenantID, after uuid.UUID) (lines []json.RawMessage, last uuid.UUID, err error) {
	var rows []db.ListExportContactsRow
	if err := w.DB.InTenant(ctx, tenantID, func(q *db.Queries) (err error) {
		rows, err = q.ListExportContacts(ctx, db.ListExportContactsParams{TenantID: tenantID, After: after, PageSize: batch})
		return err
	}); err != nil {
		return nil, last, err
	}
	for _, row := range rows {
		plain, err := visitor.OpenContact(w.Box, tenantID, row.ID, row.EncryptedValue)
		if err != nil {
			return nil, last, err
		}
		line, err := json.Marshal(struct {
			ID        uuid.UUID  `json:"id"`
			VisitorID uuid.UUID  `json:"visitor_id"`
			Type      string     `json:"type"`
			Value     string     `json:"value"`
			Verified  *time.Time `json:"verified_at"`
			Primary   bool       `json:"is_primary"`
		}{row.ID, row.VisitorID, row.ContactType, plain, row.VerifiedAt, row.IsPrimary})
		if err != nil {
			return nil, last, err
		}
		lines, last = append(lines, line), row.ID
	}
	return lines, last, nil
}

// write turns pages of JSON objects into one CSV file. All objects have the same names in the
// same order.
func (w *Worker) write(ctx context.Context, archive *zip.Writer, name string, page func(after uuid.UUID) ([]json.RawMessage, uuid.UUID, error)) error {
	entry, err := archive.Create(name + ".csv")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(entry, "\ufeff"); err != nil { // Without it, Excel guesses the wrong encoding.
		return err
	}
	out := csv.NewWriter(entry)
	out.UseCRLF = true
	var after uuid.UUID
	for first := true; ; first = false {
		if err := ctx.Err(); err != nil {
			return err
		}
		lines, last, err := page(after)
		if err != nil {
			return err
		}
		for i, line := range lines {
			names, cells, err := flatten(line)
			if err != nil {
				return err
			}
			if first && i == 0 {
				_ = out.Write(names) // The error stays in out.
			}
			_ = out.Write(cells)
		}
		if out.Flush(); out.Error() != nil {
			return out.Error()
		}
		if len(lines) < batch {
			return nil
		}
		after = last
	}
}

// flatten reads the names and values of an object in the order in which they stand.
func flatten(line json.RawMessage) (names, cells []string, err error) {
	decoder := json.NewDecoder(bytes.NewReader(line))
	if _, err := decoder.Token(); err != nil {
		return nil, nil, fmt.Errorf("read row: %w", err)
	}
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return nil, nil, fmt.Errorf("read row: %w", err)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, nil, fmt.Errorf("read row: %w", err)
		}
		cell := string(value)
		switch {
		case cell == "null":
			cell = ""
		case value[0] == '"':
			if err := json.Unmarshal(value, &cell); err != nil {
				return nil, nil, fmt.Errorf("read row: %w", err)
			}
		}
		names, cells = append(names, fmt.Sprint(name)), append(cells, report.Harmless(cell))
	}
	return names, slices.Clip(cells), nil
}
