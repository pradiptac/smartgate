package server_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/malware"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

const cleanPDF = "%PDF-1.7 a passport"

var infectedPDF = "%PDF-1.7 " + strings.Join([]string{"EICAR", "STANDARD", "ANTIVIRUS", "TEST", "FILE"}, "-")

func passport(size int) object {
	return object{"document_type": "passport", "mime_type": "application/pdf", "file_size_bytes": size}
}

type upload struct {
	ID      uuid.UUID      `json:"id"`
	Version int            `json:"version"`
	Upload  storage.Upload `json:"upload"`
}

func send(t *testing.T, u upload, file string) int {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), u.Upload.Method, u.Upload.URL, strings.NewReader(file))
	testkit.Must(t, err)
	for name, value := range u.Upload.Headers {
		r.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(r)
	testkit.Must(t, err)
	testkit.Must(t, response.Body.Close())
	return response.StatusCode
}

type scannerFunc func([]byte) (string, error)

func (f scannerFunc) Scan(_ context.Context, file []byte) (string, error) { return f(file) }

// runFiles lets the worker do everything that is due.
func runFiles(t *testing.T, e *testkit.Env, scanner malware.Scanner) {
	t.Helper()
	if scanner == nil {
		scanner = malware.Development{}
	}
	log := slog.New(slog.DiscardHandler)
	files := &document.Worker{DB: e.Worker, Box: e.Box, Store: e.Store, Scanner: scanner, Log: log, Now: e.Clock.Now}
	// New events are due by the clock of the database, which runs ahead of the test's.
	due := func() time.Time { return e.Clock.Now().Add(time.Minute) }
	worker := &outbox.Worker{DB: e.Worker, Box: e.Box, Handlers: files.Handlers(), Log: log, Now: due, Timeout: document.HandlerTimeout}
	for {
		n, err := worker.RunOnce(context.Background())
		testkit.Must(t, err)
		if n == 0 {
			break
		}
	}
	var dead int
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM outbox_events WHERE status = 'dead'`).Scan(&dead))
	if dead > 0 {
		t.Errorf("%d events failed for good", dead)
	}
}

// desktop is one receptionist with one visitor.
type desktop struct {
	*testkit.Env
	acme      *testkit.Tenant
	front     testkit.Option
	visitorID uuid.UUID
}

func newDesktop(t *testing.T) *desktop {
	t.Helper()
	e := testkit.New(t)
	acme := e.NewTenant(t, "acme")
	front := desk(t, acme, "front")
	return &desktop{Env: e, acme: acme, front: front, visitorID: add(t, e, front, "/reception/visitors",
		object{"full_name": "Asha", "mobile": "98765 43210", "location_id": acme.LocationID})}
}

func (d *desktop) start(t *testing.T, body object) upload {
	t.Helper()
	var u upload
	d.Do(t, http.MethodPost, "/reception/visitors/"+d.visitorID.String()+"/documents", body, d.front).Want(201, "").Decode(&u)
	return u
}

func (d *desktop) act(t *testing.T, id uuid.UUID, action string, body any) *testkit.Response {
	t.Helper()
	return d.Do(t, http.MethodPost, "/reception/documents/"+id.String()+"/"+action, body, d.front)
}

// uploaded sends a file as far as quarantine.
func (d *desktop) uploaded(t *testing.T, file string, changes object) upload {
	t.Helper()
	u := d.start(t, passport(len(file)).with(changes))
	if status := send(t, u, file); status != 200 {
		t.Fatalf("upload: %d", status)
	}
	expect(t, "after upload", scanStatus(t, d.act(t, u.ID, "complete", nil).Want(200, "")), "quarantined")
	return u
}

func scanStatus(t *testing.T, r *testkit.Response) string {
	t.Helper()
	var s struct {
		ScanStatus string `json:"scan_status"`
	}
	r.Decode(&s)
	return s.ScanStatus
}

// history describes the documents of the visitor, the newest first.
func (d *desktop) history(t *testing.T) string {
	t.Helper()
	var list struct {
		Items []struct {
			Version      int
			ScanStatus   string     `json:"scan_status"`
			ReviewStatus string     `json:"review_status"`
			Replaced     bool       `json:"replaced"`
			DeletedAt    *time.Time `json:"deleted_at"`
			Reviews      []struct{ Decision, Reason string }
		}
	}
	d.Do(t, http.MethodGet, "/reception/visitors/"+d.visitorID.String()+"/documents", nil, d.front).Want(200, "").Decode(&list)
	all := []string{}
	for _, item := range list.Items {
		text := fmt.Sprintf("v%d %s %s", item.Version, item.ScanStatus, item.ReviewStatus)
		if item.Replaced {
			text += " replaced"
		}
		if item.DeletedAt != nil {
			text += " deleted"
		}
		for _, r := range item.Reviews {
			text += fmt.Sprintf(" [%s %s]", r.Decision, r.Reason)
		}
		all = append(all, text)
	}
	return strings.Join(all, "; ")
}

func (d *desktop) queue(t *testing.T, as testkit.Option) int {
	t.Helper()
	var page struct{ Items []any }
	d.Do(t, http.MethodGet, "/reception/documents/pending", nil, as).Want(200, "").Decode(&page)
	return len(page.Items)
}

func (d *desktop) objectKey(t *testing.T, id uuid.UUID) (key string) {
	t.Helper()
	testkit.Must(t, d.Owner.QueryRow(context.Background(), `SELECT object_key FROM visitor_documents WHERE id = $1`, id).Scan(&key))
	return key
}

func (d *desktop) exists(t *testing.T, key string) bool {
	t.Helper()
	body, err := d.Store.Get(context.Background(), key)
	if errors.Is(err, storage.ErrNotFound) {
		return false
	}
	testkit.Must(t, err)
	testkit.Must(t, body.Close())
	return true
}

func TestDocumentFromUploadToReview(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	u := d.start(t, passport(len(cleanPDF)))
	d.act(t, u.ID, "complete", nil).Want(409, "UPLOAD_MISSING")
	if status := send(t, u, cleanPDF+"!"); status < 400 {
		t.Fatalf("a larger file was accepted: %d", status)
	}
	if status := send(t, u, cleanPDF); status != 200 {
		t.Fatalf("upload: %d", status)
	}
	quarantine := d.objectKey(t, u.ID)
	for range 2 { // A repeated request changes nothing.
		expect(t, "complete", scanStatus(t, d.act(t, u.ID, "complete", nil).Want(200, "")), "quarantined")
	}

	// Nobody sees the file before its check.
	for action, body := range map[string]any{"open": nil, "verify": nil, "reject": object{"reason": "Blurred"}} {
		d.act(t, u.ID, action, body).Want(409, "DOCUMENT_NOT_READY")
	}
	if n := d.queue(t, d.front); n != 0 {
		t.Errorf("%d documents to review before the check", n)
	}
	runFiles(t, d.Env, nil)
	expect(t, "history", d.history(t), "v1 clean pending")
	if n := d.queue(t, d.front); n != 1 {
		t.Errorf("%d documents to review", n)
	}
	final := d.objectKey(t, u.ID)
	if final == quarantine || !strings.HasPrefix(final, "tenant/"+d.acme.TenantID.String()+"/visitor-documents/") || d.exists(t, quarantine) {
		t.Errorf("the checked file is at %s", final)
	}

	// The link is short-lived, and says nothing without its signature.
	var opened struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	response := d.act(t, u.ID, "open", nil).Want(200, "")
	response.Decode(&opened)
	expect(t, "caching", response.Header.Get("Cache-Control"), "no-store")
	if status, file := fetch(t, opened.URL); status != 200 || string(file) != cleanPDF {
		t.Errorf("opened: %d %q", status, file)
	}
	if status, _ := fetch(t, strings.Split(opened.URL, "?")[0]); status != 403 {
		t.Errorf("without a signature: %d", status)
	}
	if !strings.Contains(opened.URL, "X-Amz-Expires=60&") || opened.ExpiresAt != d.Clock.Now().Add(time.Minute) {
		t.Errorf("the link works until %s: %s", opened.ExpiresAt, opened.URL)
	}

	d.act(t, u.ID, "reject", object{"reason": "  "}).Want(422, "INVALID_REQUEST")
	d.act(t, u.ID, "verify", nil).Want(204, "")
	d.act(t, u.ID, "verify", nil).Want(409, "ALREADY_REVIEWED")
	d.Clock.Advance(time.Second)
	d.act(t, u.ID, "reject", object{"reason": "Forged"}).Want(204, "")
	d.act(t, u.ID, "reject", object{"reason": "Forged"}).Want(409, "ALREADY_REVIEWED")
	d.act(t, u.ID, "verify", nil).Want(409, "ALREADY_REVIEWED")
	expect(t, "history", d.history(t), "v1 clean rejected [verified ] [rejected Forged]")
	expect(t, "audit", first(auditTrail(t, d.Env, u.ID)),
		"visitor.document.uploaded, visitor.document.viewed, visitor.document.verified, visitor.document.rejected")
}

func TestDocumentVersions(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	one := d.uploaded(t, cleanPDF, nil)
	runFiles(t, d.Env, nil)
	d.Clock.Advance(time.Second)
	two := d.uploaded(t, cleanPDF+" again", object{"replaces": one.ID})
	if two.Version != 2 {
		t.Errorf("version %d", two.Version)
	}
	// Until the new version is known to be good, the old one stays usable.
	d.act(t, one.ID, "open", nil).Want(200, "")
	expect(t, "history", d.history(t), "v2 quarantined pending; v1 clean pending")
	runFiles(t, d.Env, nil)
	expect(t, "history", d.history(t), "v2 clean pending; v1 clean pending replaced")
	if n := d.queue(t, d.front); n != 1 {
		t.Errorf("%d documents to review", n)
	}
	d.act(t, one.ID, "verify", nil).Want(409, "DOCUMENT_REPLACED")
	d.act(t, one.ID, "open", nil).Want(200, "")
	d.act(t, two.ID, "verify", nil).Want(204, "")

	// A document of another visitor cannot be continued.
	other := add(t, d.Env, d.front, "/reception/visitors", object{"full_name": "Ravi", "mobile": "98765 43211", "location_id": d.acme.LocationID})
	for _, replaces := range []uuid.UUID{two.ID, uuid.New()} {
		d.Do(t, http.MethodPost, "/reception/visitors/"+other.String()+"/documents", passport(5).with(object{"replaces": replaces}), d.front).Want(422, "INVALID_REQUEST")
	}
}

func TestOnlyDocumentsAreAccepted(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	path := "/reception/visitors/" + d.visitorID.String() + "/documents"
	for name, body := range map[string]object{
		"web page":     {"mime_type": "text/html"},
		"SVG":          {"mime_type": "image/svg+xml"},
		"unknown type": {"document_type": "aadhaar"},
		"empty":        {"file_size_bytes": 0},
		"too large":    {"file_size_bytes": 10<<20 + 1},
	} {
		t.Run(name, func(t *testing.T) {
			d.Do(t, http.MethodPost, path, passport(5).with(body), d.front).Want(422, "INVALID_REQUEST")
		})
	}

	for name, test := range map[string]struct{ mime, file string }{
		"page as PDF":      {"application/pdf", "<script>alert(1)</script>"},
		"PNG as JPEG":      {"image/jpeg", "\x89PNG\r\n\x1a\n0000"},
		"program as PNG":   {"image/png", "MZ\x90\x00 program"},
		"cut off too soon": {"image/png", "\x89PN"},
	} {
		t.Run(name, func(t *testing.T) {
			u := d.start(t, passport(len(test.file)).with(object{"mime_type": test.mime}))
			if status := send(t, u, test.file); status != 200 {
				t.Fatalf("upload: %d", status)
			}
			d.act(t, u.ID, "complete", nil).Want(422, "WRONG_FILE")
			expect(t, "afterwards", scanStatus(t, d.act(t, u.ID, "complete", nil).Want(200, "")), "failed")
			runFiles(t, d.Env, nil)
			if d.exists(t, d.objectKey(t, u.ID)) {
				t.Error("the file is still there")
			}
		})
	}
	for mime, file := range map[string]string{"image/png": "\x89PNG\r\n\x1a\n0000", "image/jpeg": "\xff\xd8\xff\xe0 photo"} {
		d.uploaded(t, file, object{"mime_type": mime})
	}
}

func TestMalwareIsNeverShown(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	u := d.uploaded(t, infectedPDF, nil)
	key := d.objectKey(t, u.ID)
	runFiles(t, d.Env, nil)
	expect(t, "history", d.history(t), "v1 infected pending deleted")
	if d.exists(t, key) {
		t.Error("the infected file is still there")
	}
	for action, body := range map[string]any{"open": nil, "verify": nil} {
		d.act(t, u.ID, action, body).Want(409, "DOCUMENT_NOT_READY")
	}
	actions, contents := auditTrail(t, d.Env, u.ID)
	expect(t, "audit", actions, "visitor.document.uploaded, visitor.document.refused")
	if !strings.Contains(contents, "EICAR") {
		t.Errorf("the audit log does not name the malware: %s", contents)
	}
}

func TestScannerOutage(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	u := d.uploaded(t, cleanPDF, nil)
	broken := scannerFunc(func([]byte) (string, error) { return "", errors.New("connection refused") })
	runFiles(t, d.Env, broken)
	d.Clock.Advance(time.Hour)
	runFiles(t, d.Env, broken)
	d.front = again(t, d)
	expect(t, "during the outage", d.history(t), "v1 quarantined pending")
	d.act(t, u.ID, "open", nil).Want(409, "DOCUMENT_NOT_READY")
	d.Clock.Advance(time.Hour)
	runFiles(t, d.Env, nil)
	d.front = again(t, d)
	expect(t, "afterwards", d.history(t), "v1 clean pending")

	// A file that can never be checked is refused in the end.
	stuck := d.uploaded(t, cleanPDF, nil)
	_, err := d.Owner.Exec(context.Background(), `UPDATE outbox_events SET attempts = max_attempts - 1 WHERE event_type = $1 AND status = 'pending'`, document.EventCheck)
	testkit.Must(t, err)
	key := d.objectKey(t, stuck.ID)
	runFiles(t, d.Env, broken)
	expect(t, "given up", d.history(t), "v1 failed pending deleted; v1 clean pending")
	if d.exists(t, key) {
		t.Error("the file is still there")
	}
}

// again signs a receptionist in after the clock moved on.
func again(t *testing.T, d *desktop) testkit.Option {
	t.Helper()
	return desk(t, d.acme, "later"+uuid.NewString()[:8])
}

func TestFileCannotBeSwappedAfterTheUpload(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	swapped := "%PDF-1.7 another one"
	u := d.uploaded(t, swapped, nil)
	if status := send(t, u, "%PDF-1.7 ANOTHER ONE"); status != 200 {
		t.Fatalf("the second upload: %d", status)
	}
	runFiles(t, d.Env, scannerFunc(func([]byte) (string, error) { return "", nil }))
	expect(t, "history", d.history(t), "v1 failed pending deleted")

	// After the check, the upload link no longer reaches the file that people see.
	good := d.uploaded(t, cleanPDF, nil)
	runFiles(t, d.Env, nil)
	send(t, good, strings.ToUpper(cleanPDF))
	var opened struct{ URL string }
	d.act(t, good.ID, "open", nil).Want(200, "").Decode(&opened)
	if _, file := fetch(t, opened.URL); string(file) != cleanPDF {
		t.Errorf("opened %q", file)
	}
}

func TestDocumentsAreDeletedInTime(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	kept := d.uploaded(t, cleanPDF, nil)
	d.Clock.Advance(time.Second)
	abandoned := d.start(t, passport(len(cleanPDF)))
	send(t, abandoned, cleanPDF)
	runFiles(t, d.Env, nil)
	d.act(t, kept.ID, "verify", nil).Want(204, "")
	send(t, kept, strings.ToUpper(cleanPDF))
	late := "tenant/" + d.acme.TenantID.String() + "/quarantine/" + kept.ID.String()
	if !d.exists(t, late) {
		t.Fatal("the late file did not arrive, so this test proves nothing")
	}

	d.Clock.Advance(25 * time.Hour)
	runFiles(t, d.Env, nil)
	d.front = again(t, d)
	expect(t, "after a day", d.history(t), "v1 awaiting_upload pending deleted; v1 clean verified [verified ]")
	if d.exists(t, d.objectKey(t, abandoned.ID)) {
		t.Error("the abandoned upload is still there")
	}
	if d.exists(t, late) {
		t.Error("a file that was sent after the check is still there")
	}
	expect(t, "late completion", scanStatus(t, d.act(t, abandoned.ID, "complete", nil).Want(200, "")), "awaiting_upload")

	d.Clock.Advance(88 * 24 * time.Hour)
	runFiles(t, d.Env, nil)
	if !d.exists(t, d.objectKey(t, kept.ID)) {
		t.Error("deleted before its time")
	}
	d.Clock.Advance(25 * time.Hour)
	runFiles(t, d.Env, nil)
	if d.exists(t, d.objectKey(t, kept.ID)) {
		t.Error("kept for more than 90 days")
	}
	d.front = again(t, d)
	d.act(t, kept.ID, "open", nil).Want(409, "DOCUMENT_DELETED")
	expect(t, "the record stays", d.history(t), "v1 awaiting_upload pending deleted; v1 clean verified deleted [verified ]")
	expect(t, "audit", first(auditTrail(t, d.Env, kept.ID)), "visitor.document.uploaded, visitor.document.verified, visitor.document.deleted")
}

// TestDeletionDuringTheCheck deletes a document while the scanner looks at it.
func TestDeletionDuringTheCheck(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	u := d.uploaded(t, cleanPDF, nil)
	runFiles(t, d.Env, scannerFunc(func([]byte) (string, error) {
		_, err := d.Owner.Exec(context.Background(), `UPDATE visitor_documents SET deleted_at = now()`)
		return "", err
	}))
	folder := "tenant/" + d.acme.TenantID.String()
	var group uuid.UUID
	testkit.Must(t, d.Owner.QueryRow(context.Background(), `SELECT document_group_id FROM visitor_documents WHERE id = $1`, u.ID).Scan(&group))
	for _, key := range []string{folder + "/quarantine/" + u.ID.String(), folder + "/visitor-documents/" + group.String() + "/1"} {
		if d.exists(t, key) {
			t.Errorf("%s is still there", key)
		}
	}
}

func TestDocumentAccess(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	globex := d.NewTenant(t, "globex")
	boss := d.acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)
	plant := add(t, d.Env, boss, "/admin/locations", object{"company_id": d.acme.CompanyID, "name": "Plant", "timezone": "Asia/Kolkata"})
	u := d.uploaded(t, cleanPDF, nil)
	runFiles(t, d.Env, nil)

	path := "/reception/documents/" + u.ID.String()
	for who, test := range map[string]struct {
		as     testkit.Option
		status int
		code   string
	}{
		"other location": {d.acme.NewUser(t, "back", rbac.RoleReception, rbac.Scope{Type: rbac.LocationScope, ID: plant}).SignIn(t), 404, "NOT_FOUND"},
		"other tenant":   {globex.NewUser(t, "stranger", rbac.RoleReception).SignIn(t), 404, "NOT_FOUND"},
		"security":       {d.acme.NewUser(t, "guard", rbac.RoleSecurity).SignIn(t), 403, "FORBIDDEN"},
		"auditor":        {d.acme.NewUser(t, "auditor", rbac.RoleAuditor).SignIn(t), 403, "FORBIDDEN"},
		"HR":             {d.acme.NewUser(t, "hr", rbac.RoleHRAdmin).SignIn(t), 403, "FORBIDDEN"},
	} {
		t.Run(who, func(t *testing.T) {
			for action, body := range map[string]any{"complete": nil, "open": nil, "verify": nil, "reject": object{"reason": "x"}} {
				d.Do(t, http.MethodPost, path+"/"+action, body, test.as).Want(test.status, test.code)
			}
			if test.status == 404 {
				if n := d.queue(t, test.as); n != 0 {
					t.Errorf("sees %d documents to review", n)
				}
			} else {
				d.Do(t, http.MethodGet, "/reception/documents/pending", nil, test.as).Want(403, "FORBIDDEN")
			}
		})
	}
	expect(t, "history", d.history(t), "v1 clean pending")
	expect(t, "audit", first(auditTrail(t, d.Env, u.ID)), "visitor.document.uploaded")
	d.Do(t, http.MethodPost, path+"/verify", nil, boss).Want(204, "")
}

func TestOnlyOneDecisionAtATime(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	u := d.uploaded(t, cleanPDF, nil)
	runFiles(t, d.Env, nil)
	statuses := make([]int, 6)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() { statuses[i] = d.act(t, u.ID, "verify", nil).Status })
	}
	wg.Wait()
	verified := 0
	for _, status := range statuses {
		if status == 204 {
			verified++
		}
	}
	if verified != 1 {
		t.Errorf("got %v", statuses)
	}
	expect(t, "history", d.history(t), "v1 clean verified [verified ]")
}

func TestVisitorUploadsDocuments(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	acme, globex := e.NewTenant(t, "acme"), e.NewTenant(t, "globex")
	mine := verifyContact(t, e, acme, "email", "asha@example.com")
	theirs := verifyContact(t, e, acme, "email", "ravi@example.com")
	begin := func(token string, changes object) *testkit.Response {
		return e.Do(t, http.MethodPost, "/public/acme/documents/presign", passport(len(cleanPDF)).with(object{"verification_token": token}).with(changes))
	}
	begin("guess", nil).Want(422, "CONTACT_NOT_VERIFIED")
	begin(mine, object{"mime_type": "text/html"}).Want(422, "INVALID_REQUEST")
	var u upload
	begin(mine, nil).Want(201, "").Decode(&u)
	send(t, u, cleanPDF)

	ask := func(slug, action, token string) *testkit.Response {
		return e.Do(t, http.MethodPost, "/public/"+slug+"/documents/"+u.ID.String()+"/"+action, object{"verification_token": token})
	}
	for _, action := range []string{"complete", "status"} {
		ask("acme", action, theirs).Want(404, "NOT_FOUND")
		ask("acme", action, "guess").Want(422, "CONTACT_NOT_VERIFIED")
		ask("globex", action, mine).Want(422, "CONTACT_NOT_VERIFIED")
	}
	begin(theirs, object{"replaces": u.ID}).Want(422, "INVALID_REQUEST")
	expect(t, "complete", scanStatus(t, ask("acme", "complete", mine).Want(200, "")), "quarantined")
	runFiles(t, e, nil)
	expect(t, "status", scanStatus(t, ask("acme", "status", mine).Want(200, "")), "clean")
	begin(mine, object{"replaces": u.ID}).Want(201, "").Decode(&u)
	if u.Version != 2 {
		t.Errorf("version %d", u.Version)
	}

	// It does not appear in the register, and goes after a day unless a booking takes it.
	var page struct{ Items []any }
	e.Do(t, http.MethodGet, "/reception/documents/pending", nil, acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t)).Want(200, "").Decode(&page)
	if len(page.Items) != 0 {
		t.Errorf("reception sees %v", page.Items)
	}
	for range 8 {
		begin(mine, nil).Want(201, "")
	}
	begin(mine, nil).Want(429, "TOO_MANY_DOCUMENTS")
	e.Clock.Advance(25 * time.Hour)
	runFiles(t, e, nil)
	var left int
	testkit.Must(t, e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM visitor_documents WHERE deleted_at IS NULL`).Scan(&left))
	if left != 0 {
		t.Errorf("%d uploads left after a day", left)
	}

	_, err := e.Owner.Exec(context.Background(), `UPDATE tenant_settings SET public_booking_enabled = false WHERE tenant_id = $1`, globex.TenantID)
	testkit.Must(t, err)
	e.Do(t, http.MethodPost, "/public/globex/documents/presign", passport(5).with(object{"verification_token": "x"})).Want(403, "BOOKING_DISABLED")
}

func TestPublicUploadsAreRateLimited(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.NewTenant(t, "acme")
	body := passport(5).with(object{"verification_token": "guess"})
	for range 30 {
		e.Do(t, http.MethodPost, "/public/acme/documents/presign", body).Want(422, "CONTACT_NOT_VERIFIED")
	}
	e.Do(t, http.MethodPost, "/public/acme/documents/presign", body).Want(429, "RATE_LIMITED")
}

// The largest file that is allowed has to get through every step.
func TestLargestFile(t *testing.T) {
	t.Parallel()
	d := newDesktop(t)
	file := append([]byte("%PDF-1.7 "), bytes.Repeat([]byte("x"), 10<<20-9)...)
	u := d.uploaded(t, string(file), nil)
	runFiles(t, d.Env, scannerFunc(func(got []byte) (string, error) {
		if !bytes.Equal(got, file) {
			return "", errors.New("the scanner got another file")
		}
		return "", nil
	}))
	expect(t, "history", d.history(t), "v1 clean pending")
	d.act(t, u.ID, "open", nil).Want(200, "")
}
