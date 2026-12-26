package server_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/privacy"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

func (l *lobby) sweep(t *testing.T) {
	t.Helper()
	var log bytes.Buffer
	s := &privacy.Sweeper{DB: l.Worker, Box: l.Box, Log: slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelError})), Now: l.Clock.Now}
	testkit.Must(t, s.RunOnce(context.Background()))
	if log.Len() > 0 {
		t.Errorf("sweep: %s", log.String())
	}
	l.work(t)
}

// traces names every table that still contains a text.
func (l *lobby) traces(t *testing.T, text string) string {
	t.Helper()
	ctx := context.Background()
	rows, err := l.Owner.Query(ctx, `SELECT relname::text FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind = 'r' ORDER BY 1`)
	testkit.Must(t, err)
	tables := []string{}
	for rows.Next() {
		var name string
		testkit.Must(t, rows.Scan(&name))
		tables = append(tables, name)
	}
	testkit.Must(t, rows.Err())
	found := []string{}
	for _, table := range tables {
		var n int
		testkit.Must(t, l.Owner.QueryRow(ctx, `SELECT count(*) FROM `+table+` r WHERE strpos(lower(to_jsonb(r)::text), lower($1)) > 0`, text).Scan(&n))
		if n > 0 {
			found = append(found, table)
		}
	}
	return strings.Join(found, " ")
}

func (l *lobby) visitorOf(t *testing.T, k ticket) uuid.UUID {
	t.Helper()
	return l.see(t, k.id).People[0].VisitorID
}

func (l *lobby) forget(t *testing.T, as testkit.Option, id uuid.UUID) *testkit.Response {
	t.Helper()
	return l.Do(t, http.MethodDelete, "/admin/visitors/"+id.String(), nil, as)
}

func TestVisitorIsForgottenAfterTheRetentionPeriod(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k := c.booked(t)
	id := c.visitorOf(t, k)
	c.Do(t, http.MethodPut, "/reception/visitors/"+id.String()+"/photo", photo(t, 60), c.front).Want(204, "")
	c.work(t)
	c.approve(t, k.id)
	c.identity(t, "verified")
	var picture, file, hash string
	testkit.Must(t, c.Owner.QueryRow(context.Background(), `SELECT p.object_key, d.object_key, encode(vc.lookup_hmac, 'hex')
		FROM visitor_photos p, visitor_documents d, visitor_contacts vc`).Scan(&picture, &file, &hash))
	// Someone else who asked for a code and never came.
	startChallenge(t, c.Env, "acme", "mobile", "98765 40000")
	c.Clock.Advance(c.start.Sub(c.Clock.Now()))
	token := c.passes(t, k)[0].Token
	c.through(t, "entry", token).Want(200, "")
	c.Clock.Advance(30 * time.Minute)
	c.through(t, "exit", token).Want(200, "")
	c.work(t)

	c.Clock.Advance(365 * 24 * time.Hour)
	c.sweep(t)
	expect(t, "before its time", getVisitor(t, c.Env, c.front, id).FullName, "Meera Nair")
	c.Clock.Advance(25 * time.Hour)
	c.sweep(t)

	expect(t, "tables with the name", c.traces(t, "Meera"), "")
	expect(t, "tables with the hash of the address", c.traces(t, hash), "")
	expectCount(t, "contacts", c.scalar(t, `SELECT count(*) FROM visitor_contacts`), 0)
	expectCount(t, "codes", c.scalar(t, `SELECT count(*) FROM contact_challenges`), 0)
	for _, key := range []string{picture, file} {
		if body, err := c.Store.Get(context.Background(), key); err == nil {
			_ = body.Close()
			t.Errorf("%s is still there", key)
		}
	}
	c.Do(t, http.MethodGet, "/reception/visitors/"+id.String(), nil, c.front).Want(404, "NOT_FOUND")
	expect(t, "the visit stays", c.see(t, k.id).People[0].FullName, "Deleted visitor")
	expect(t, "entries stay", c.events(t, c.lead, ""), "exit PASS_VALID, entry PASS_VALID")
	actions, _ := auditTrail(t, c.Env, id)
	expect(t, "audit", actions[strings.LastIndex(actions, " ")+1:], "visitor.details_deleted")

	// The next sweep is a day later, and finds nothing.
	jobs := c.scalar(t, `SELECT count(*) FROM data_retention_jobs WHERE status = 'completed'`)
	c.sweep(t)
	expectCount(t, "sweeps", c.scalar(t, `SELECT count(*) FROM data_retention_jobs`), jobs)
	expectCount(t, "counted", c.scalar(t, `SELECT sum(deleted_count)::int FROM data_retention_jobs WHERE data_class = 'visitors'`), 1)
}

func TestVisitorIsKeptWhileNeeded(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, err := c.Owner.Exec(context.Background(), `UPDATE tenant_settings SET visitor_retention_days = 1`)
	testkit.Must(t, err)
	k, token := c.expected(t)
	id := c.visitorOf(t, k)
	overdue := func() {
		t.Helper()
		_, err := c.Owner.Exec(context.Background(), `UPDATE visitors SET retention_until = $1`, c.Clock.Now().Add(-time.Hour))
		testkit.Must(t, err)
		c.Clock.Advance(24 * time.Hour)
		c.sweep(t)
		expect(t, "kept", getVisitor(t, c.Env, c.front, id).FullName, "Meera Nair")
	}
	c.forget(t, c.front, id).Want(403, "FORBIDDEN")
	c.forget(t, c.boss, id).Want(409, "VISITOR_EXPECTED")
	c.through(t, "entry", token).Want(200, "")
	c.forget(t, c.boss, id).Want(409, "VISITOR_INSIDE")
	overdue()
	c.through(t, "exit", token).Want(200, "")
	entry := add(t, c.Env, c.boss, "/admin/restrictions", object{"visitor_id": id, "type": "watch", "reason": "Took a badge home"})
	c.forget(t, c.boss, id).Want(409, "VISITOR_RESTRICTED")
	overdue()
	c.Do(t, http.MethodPost, "/admin/restrictions/"+entry.String()+"/lift", nil, c.boss).Want(204, "")

	globex := c.NewTenant(t, "globex")
	c.forget(t, globex.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t), id).Want(404, "NOT_FOUND")
	c.forget(t, c.boss, id).Want(204, "")
	c.forget(t, c.boss, id).Want(404, "NOT_FOUND")
	expect(t, "tables with the name", c.traces(t, "Meera"), "")

	// The same person can come back, as somebody new.
	again := add(t, c.Env, c.front, "/reception/visitors", object{"full_name": "Meera Nair", "mobile": "98765 43210", "location_id": c.acme.LocationID})
	if again == id {
		t.Error("a deleted record came back")
	}
}
