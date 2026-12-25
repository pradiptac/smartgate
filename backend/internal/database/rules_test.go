package database_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

// checkIn records an entry for the seeded booking.
const checkIn = `
	INSERT INTO visit_sessions (tenant_id, booking_id, booking_visitor_id, pass_id, location_id, checked_in_at, checked_in_gate_id)
	SELECT p.tenant_id, p.booking_id, p.booking_visitor_id, p.id, g.location_id, now(), g.id
	FROM visitor_passes p JOIN gates g ON g.tenant_id = p.tenant_id WHERE p.pass_number = 'P-1'`

func TestOnlyOneOfManySimultaneousEntriesSucceeds(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	seed(t, d.Owner, "tenant-a")
	ctx := context.Background()
	exec(t, d.Owner, "ALTER TABLE gate_events DISABLE TRIGGER append_only; DELETE FROM gate_event_reviews; DELETE FROM gate_events; DELETE FROM visit_sessions")

	var succeeded atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 20 {
		wg.Go(func() {
			<-start
			_, err := d.Owner.Exec(ctx, checkIn)
			if err == nil {
				succeeded.Add(1)
			} else if code(err) != uniqueViolation {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()
	if succeeded.Load() != 1 {
		t.Fatalf("%d entries succeeded, want 1", succeeded.Load())
	}
}

func TestPassWorksForOneEntryOnly(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	seed(t, d.Owner, "tenant-a")
	exec(t, d.Owner, "UPDATE visit_sessions SET status = 'checked_out', checked_out_at = now(), checked_out_gate_id = checked_in_gate_id")
	if _, err := d.Owner.Exec(context.Background(), checkIn); !database.IsUniqueViolation(err, "one_entry_per_pass") {
		t.Fatalf("second entry on one pass: %v", err)
	}
}

func TestEveryoneOnABookingCanBeInside(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	seed(t, d.Owner, "tenant-a")
	exec(t, d.Owner, `
		WITH friend AS (INSERT INTO visitors (tenant_id, full_name) SELECT tenant_id, 'Friend' FROM visitors RETURNING id, tenant_id),
		     person AS (INSERT INTO booking_visitors (tenant_id, booking_id, visitor_id, identity_review_status)
		                SELECT f.tenant_id, b.id, f.id, 'not_required' FROM friend f JOIN visitor_bookings b ON b.tenant_id = f.tenant_id RETURNING *)
		INSERT INTO visitor_passes (tenant_id, booking_id, booking_visitor_id, pass_number, token_hash, valid_from, valid_until)
		SELECT tenant_id, booking_id, id, 'P-2', sha256('friend'), now(), now() + interval '1 hour' FROM person`)
	exec(t, d.Owner, "UPDATE visitor_passes SET status = 'consumed' WHERE pass_number = 'P-2'")
	exec(t, d.Owner, `
		INSERT INTO visit_sessions (tenant_id, booking_id, booking_visitor_id, pass_id, location_id, checked_in_at, checked_in_gate_id)
		SELECT p.tenant_id, p.booking_id, p.booking_visitor_id, p.id, g.location_id, now(), g.id
		FROM visitor_passes p JOIN gates g ON g.tenant_id = p.tenant_id WHERE p.pass_number = 'P-2'`)
	var inside int
	testkit.Must(t, d.Owner.QueryRow(context.Background(), "SELECT count(*) FROM visit_sessions WHERE status = 'inside'").Scan(&inside))
	if inside != 2 {
		t.Fatalf("%d people inside, want 2", inside)
	}
}

// newcomer adds somebody to the seeded booking who has not come in.
const newcomer = `WITH friend AS (INSERT INTO visitors (tenant_id, full_name) SELECT tenant_id, 'Friend' FROM visitors RETURNING id, tenant_id)
	INSERT INTO booking_visitors (tenant_id, booking_id, visitor_id) SELECT f.tenant_id, b.id, f.id FROM friend f JOIN visitor_bookings b ON b.tenant_id = f.tenant_id; `

func TestDatabaseRejectsInvalidChanges(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	seed(t, d.Owner, "tenant-a")
	for name, test := range map[string]struct{ sql, code string }{
		"approved booking back to draft":         {"UPDATE visitor_bookings SET status = 'draft'", checkViolation},
		"reopened visit":                         {"UPDATE visit_sessions SET status = 'checked_out', checked_out_at = now(), checked_out_gate_id = checked_in_gate_id; UPDATE visit_sessions SET status = 'inside', checked_out_at = NULL", checkViolation},
		"revived pass":                           {"UPDATE visitor_passes SET status = 'expired'; UPDATE visitor_passes SET status = 'active'", checkViolation},
		"device active without approval":         {"UPDATE registered_devices SET status = 'active'", checkViolation},
		"revoked device back in use":             {"UPDATE registered_devices SET status = 'revoked', revoked_at = now(); UPDATE registered_devices SET status = 'active', revoked_at = NULL, approved_at = now()", checkViolation},
		"checkout without a gate":                {"UPDATE visit_sessions SET status = 'checked_out', checked_out_at = now()", checkViolation},
		"exception without a reason":             {"UPDATE visit_sessions SET status = 'exception_closed', checked_out_at = now()", checkViolation},
		"rejection without a reason":             {"UPDATE booking_approvals SET decision = 'rejected', decided_at = now(), decided_by = (SELECT id FROM users)", checkViolation},
		"document rejected without a reason":     {"INSERT INTO visitor_document_reviews (tenant_id, document_id, reviewer_user_id, decision) SELECT d.tenant_id, d.id, u.id, 'rejected' FROM visitor_documents d, users u", checkViolation},
		"approval without a decision":            {"UPDATE visitor_passes SET status = 'expired'; UPDATE visitor_bookings SET status = 'pending_approval'; UPDATE visitor_bookings SET status = 'approved', decided_at = now()", checkViolation},
		"manual exception without a reason":      {"INSERT INTO gate_events (tenant_id, event_type, direction, decision_code, visit_session_id, booking_id, pass_id, gate_id, operator_user_id) SELECT tenant_id, 'manual_exception', 'exit', 'OK', visit_session_id, booking_id, pass_id, gate_id, operator_user_id FROM gate_events", checkViolation},
		"blank reason":                           {"UPDATE visit_sessions SET status = 'exception_closed', checked_out_at = now(), closed_reason = '  '", checkViolation},
		"second active pass for a person":        {newcomer + "INSERT INTO visitor_passes (tenant_id, booking_id, booking_visitor_id, pass_number, token_hash, valid_from, valid_until) SELECT p.tenant_id, p.booking_id, bv.id, 'P-' || n, sha256(convert_to('x' || n, 'UTF8')), valid_from, valid_until FROM visitor_passes p, booking_visitors bv, generate_series(8, 9) n WHERE NOT bv.is_primary", uniqueViolation},
		"new pass after entry":                   {"UPDATE visitor_passes SET status = 'expired'; INSERT INTO visitor_passes (tenant_id, booking_id, booking_visitor_id, pass_number, token_hash, valid_from, valid_until) SELECT tenant_id, booking_id, booking_visitor_id, 'P-9', sha256('x'), valid_from, valid_until FROM visitor_passes", checkViolation},
		"pass without an approval":               {newcomer + "UPDATE visitor_passes SET status = 'expired'; UPDATE visitor_bookings SET status = 'cancelled'; INSERT INTO visitor_passes (tenant_id, booking_id, booking_visitor_id, pass_number, token_hash, valid_from, valid_until) SELECT p.tenant_id, p.booking_id, bv.id, 'P-9', sha256('x'), valid_from, valid_until FROM visitor_passes p, booking_visitors bv WHERE NOT bv.is_primary", checkViolation},
		"visit cancelled while its pass works":   {"UPDATE visitor_bookings SET status = 'cancelled'", checkViolation},
		"visit moved while its pass works":       {"UPDATE visitor_bookings SET scheduled_end = scheduled_end + interval '1 day'", checkViolation},
		"pass withdrawn without a cause":         {"UPDATE visitor_passes SET status = 'revoked', revoked_at = now()", checkViolation},
		"pass withdrawn by nobody":               {"UPDATE visitor_passes SET status = 'revoked', revoked_at = now(), revoke_cause = 'staff', revoke_reason = 'Lost'", checkViolation},
		"review of a file that was not scanned":  {"UPDATE visitor_documents SET review_status = 'verified', scan_status = 'quarantined'", checkViolation},
		"file of a checked document replaced":    {"UPDATE visitor_documents SET checksum_sha256 = sha256('other')", checkViolation},
		"infected file declared clean":           {"UPDATE visitor_documents SET scan_status = 'infected'", checkViolation},
		"rejected document verified again":       {"UPDATE visitor_documents SET review_status = 'rejected'; UPDATE visitor_documents SET review_status = 'verified'", checkViolation},
		"document without an owner":              {"INSERT INTO visitor_documents (tenant_id, document_type, object_key, mime_type, file_size_bytes) SELECT id, 'pan', 'tenant/' || id || '/quarantine/1', 'image/png', 1 FROM tenants", checkViolation},
		"document outside the tenant's folder":   {"UPDATE visitor_documents SET object_key = 'tenant/other/visitor-documents/1'", checkViolation},
		"entry event without a pass":             {"INSERT INTO gate_events (tenant_id, event_type, direction, decision_code, gate_id, operator_user_id) SELECT g.tenant_id, 'entry', 'entry', 'OK', g.id, u.id FROM gates g, users u", checkViolation},
		"finished outbox event keeps its secret": {"UPDATE outbox_events SET status = 'delivered', finished_at = now(), secret_ciphertext = 'x'", checkViolation},
		"exit through another location's gate":   {branch + "UPDATE visit_sessions SET status = 'checked_out', checked_out_at = now(), checked_out_gate_id = (SELECT id FROM gates WHERE name = 'Elsewhere')", checkViolation},
		"exit through a gate for entries":        {"UPDATE gates SET gate_type = 'entry'; UPDATE visit_sessions SET status = 'checked_out', checked_out_at = now(), checked_out_gate_id = checked_in_gate_id", checkViolation},
		"time of an entry changed":               {"UPDATE visit_sessions SET checked_in_at = checked_in_at - interval '1 hour'", checkViolation},
		"visit cancelled after somebody came":    {"UPDATE visitor_bookings SET status = 'cancelled'", checkViolation},
		"visit moved after somebody came":        {"UPDATE visitor_bookings SET scheduled_end = scheduled_end + interval '1 day'", checkViolation},
		"visit completed with somebody inside":   {"UPDATE visitor_bookings SET status = 'completed'", checkViolation},
		"restriction by contact without a hint":  {"INSERT INTO visitor_restrictions (tenant_id, contact_hmac, restriction_type, reason, created_by) SELECT tenant_id, sha256('x'), 'blocked', 'Test', id FROM users", checkViolation},
		"role scope without a unit":              {"INSERT INTO role_scopes (tenant_id, user_role_id) SELECT tenant_id, id FROM user_roles", checkViolation},
	} {
		t.Run(name, func(t *testing.T) {
			// Several statements in one Exec form one transaction.
			if _, err := d.Owner.Exec(context.Background(), test.sql); code(err) != test.code {
				t.Fatalf("got %v, want code %s", err, test.code)
			}
		})
	}
}

// branch adds a second location with a gate.
const branch = `WITH l AS (INSERT INTO locations (tenant_id, company_id, name, timezone) SELECT tenant_id, id, 'Branch', 'UTC' FROM companies RETURNING id, tenant_id)
	INSERT INTO gates (tenant_id, location_id, name, gate_type) SELECT tenant_id, id, 'Elsewhere', 'both' FROM l; `

// The rules for an entry hold whatever the code above the database does.
func TestDatabaseRejectsEntries(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	seed(t, d.Owner, "tenant-a")
	exec(t, d.Owner, "ALTER TABLE gate_events DISABLE TRIGGER append_only; DELETE FROM gate_event_reviews; DELETE FROM gate_events; DELETE FROM visit_sessions")
	const enter = "; INSERT INTO visit_sessions (tenant_id, booking_id, booking_visitor_id, pass_id, location_id, checked_in_at, checked_in_gate_id) " +
		"SELECT p.tenant_id, p.booking_id, p.booking_visitor_id, p.id, b.location_id, now(), g.id " +
		"FROM visitor_passes p JOIN visitor_bookings b ON b.id = p.booking_id JOIN gates g ON g.tenant_id = p.tenant_id WHERE g.name "
	const blocked = "UPDATE visitor_restrictions SET restriction_type = 'blocked'"
	const byContact = `INSERT INTO visitor_restrictions (tenant_id, contact_hmac, contact_hint, restriction_type, reason, created_by)
		SELECT c.tenant_id, c.lookup_hmac, 'x', 'blocked', 'Test', u.id FROM visitor_contacts c, users u`
	for name, test := range map[string]struct {
		sql, gate string
		ok        bool
	}{
		"allowed":                    {"SELECT 1", "<> 'Elsewhere'", true},
		"identity not checked":       {"UPDATE booking_visitors SET identity_review_status = 'pending'", "<> 'Elsewhere'", false},
		"gate for exits":             {"UPDATE gates SET gate_type = 'exit'", "<> 'Elsewhere'", false},
		"gate out of use":            {"UPDATE gates SET is_active = false", "<> 'Elsewhere'", false},
		"gate of another location":   {branch, "= 'Elsewhere'", false},
		"blocked":                    {blocked, "<> 'Elsewhere'", false},
		"blocked by contact":         {byContact, "<> 'Elsewhere'", false},
		"blocked until earlier":      {blocked + ", starts_at = now() - interval '2 days', ends_at = now() - interval '1 day'", "<> 'Elsewhere'", true},
		"blocked, and lifted":        {blocked + ", lifted_at = now(), lifted_by = created_by", "<> 'Elsewhere'", true},
		"cancelled visit, used pass": {"UPDATE visitor_bookings SET status = 'cancelled'", "<> 'Elsewhere'", false},
	} {
		t.Run(name, func(t *testing.T) {
			tx, err := d.Owner.Begin(context.Background())
			testkit.Must(t, err)
			defer func() { _ = tx.Rollback(context.Background()) }()
			_, err = tx.Exec(context.Background(), test.sql+enter+test.gate)
			if test.ok != (err == nil) || err != nil && code(err) != checkViolation {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// decide records what the meeting person decided about the seeded booking.
const decide = "UPDATE booking_approvals SET decision = 'approved', decided_at = now(), decided_by = "

func TestOnlyTheActiveMeetingPersonApproves(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	seed(t, d.Owner, "tenant-a")
	ctx := context.Background()
	const link = "UPDATE users SET employee_id = (SELECT id FROM employees LIMIT 1); "
	const undo = "; UPDATE booking_approvals SET decision = 'pending', decided_at = NULL, decided_by = NULL, is_override = false, comment = NULL"
	user := "(SELECT id FROM users LIMIT 1)"
	exec(t, d.Owner, link+decide+user+undo)
	for name, sql := range map[string]string{
		"inactive employee":  "UPDATE employees SET status = 'inactive'; " + decide + user,
		"suspended employee": "UPDATE employees SET status = 'suspended'; " + decide + user,
		"somebody else":      "UPDATE users SET employee_id = NULL; " + decide + user,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := d.Owner.Exec(ctx, sql); code(err) != checkViolation {
				t.Fatalf("got %v, want code %s", err, checkViolation)
			}
		})
	}
	// An administrator can step in, but only openly.
	exec(t, d.Owner, "UPDATE employees SET status = 'inactive'; "+decide+user+", is_override = true, comment = 'Host has left'")
}

func TestUnknownCodeCanBeRecordedAsDenied(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	seed(t, d.Owner, "tenant-a")
	exec(t, d.Owner, `INSERT INTO gate_events (tenant_id, event_type, direction, decision_code, gate_id, operator_user_id)
		SELECT g.tenant_id, 'denied', 'entry', 'PASS_UNKNOWN', g.id, u.id FROM gates g, users u`)
}

func TestLoginThatBypassesRowSecurityIsRefused(t *testing.T) {
	t.Parallel()
	d := testkit.NewDatabase(t)
	if opened, err := database.Open(context.Background(), d.Owner.Config().ConnString()); err == nil {
		opened.Close()
		t.Fatal("the owner's login was accepted")
	}
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), sql)
	testkit.Must(t, err)
}
