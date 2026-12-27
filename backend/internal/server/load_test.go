//go:build load

package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/server"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

// TestLoad measures the API over HTTP with the data of a large customer: a year with 100,000 visits.
// make load runs it. See docs/testing/performance.md.
func TestLoad(t *testing.T) {
	const guards, expected, visitors = 40, 1500, 300
	ctx := context.Background()
	c := newCheckpoint(t)
	past(t, c)
	tokens := today(t, c, expected)
	// The clock of the test stands still, so a session is made to last once, and not in each request.
	signedIn := func(session testkit.Option) testkit.Option {
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
		session(r)
		header := r.Header
		return func(r *http.Request) {
			for name, values := range header {
				r.Header[name] = values
			}
		}
	}
	teams := make([]testkit.Option, guards)
	for i := range teams {
		teams[i] = c.Lasting(t, c.acme.NewUser(t, fmt.Sprintf("guard%d", i), rbac.RoleSecurity, rbac.Scope{Type: rbac.GateScope, ID: c.acme.GateID}).SignIn(t))
		c.equip(t, teams[i])
		teams[i] = signedIn(teams[i])
	}
	lead, front, boss := signedIn(c.lead), signedIn(c.front), signedIn(c.boss)
	var category uuid.UUID
	testkit.Must(t, c.Owner.QueryRow(ctx, `INSERT INTO visitor_categories (tenant_id, name, requires_document) VALUES ($1, 'Delivery', false) RETURNING id`, c.acme.TenantID).Scan(&category))
	_, err := c.Owner.Exec(ctx, "VACUUM ANALYZE")
	testkit.Must(t, err)

	signer, err := auth.NewTokens("test:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	testkit.Must(t, err)
	shared := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	defer shared.Close() //nolint:errcheck // Test code.
	testkit.Must(t, shared.Ping(ctx).Err())
	api := httptest.NewServer(server.New(server.Dependencies{
		DB: c.App, Redis: shared, Box: c.Box, Store: c.Store, Tokens: signer, Now: c.Clock.Now, PhoneRegion: "IN", VisitorWebURL: "https://visit.example",
		Log: slog.New(slog.DiscardHandler), TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
	}))
	defer api.Close()
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 200}}
	call := func(n int, method, path string, body any, as testkit.Option, want int, into any) error {
		var content io.Reader
		if body != nil {
			encoded, err := json.Marshal(body)
			if err != nil {
				return err
			}
			content = bytes.NewReader(encoded)
		}
		r, err := http.NewRequestWithContext(ctx, method, api.URL+"/api/v1"+path, content)
		if err != nil {
			return err
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", uuid.NewString())
		r.Header.Set("X-Forwarded-For", fmt.Sprintf("10.%d.%d.%d", n>>16&255, n>>8&255, n&255)) // Everybody has an address of their own.
		if as != nil {
			as(r)
		}
		response, err := client.Do(r)
		if err != nil {
			return err
		}
		defer response.Body.Close() //nolint:errcheck // Test code.
		answer, err := io.ReadAll(response.Body)
		if err != nil {
			return err
		}
		if response.StatusCode != want {
			return fmt.Errorf("%s %s: %d %s", method, path, response.StatusCode, answer)
		}
		if into != nil {
			return json.Unmarshal(answer, into)
		}
		return nil
	}

	// One tiny write after another, beside everything else, on a connection of its own. If this stalls,
	// so does the disk, whatever the API does.
	_, err = c.Owner.Exec(ctx, `CREATE TABLE load_probe (n int); INSERT INTO load_probe VALUES (0)`)
	testkit.Must(t, err)
	probe, err := c.Owner.Acquire(ctx)
	testkit.Must(t, err)
	defer probe.Release()
	var slowest atomic.Int64
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
			begin := time.Now()
			if _, err := probe.Exec(ctx, `UPDATE load_probe SET n = n + 1`); err != nil {
				t.Errorf("the probe: %v", err)
				return
			}
			slowest.Store(max(slowest.Load(), int64(time.Since(begin))))
		}
	}()
	defer func() { close(stop); <-stopped }()

	var results strings.Builder
	fmt.Fprintf(&results, "| What | At once | Times | Per second | Half within | 95%% within | 99%% within | Slowest tiny write |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	// paced does something many times with a number of people at once, and fails if one time in
	// twenty takes longer than the target. Everybody begins once in every pace, or goes on without a
	// pause if there is none. Who is late because the last one took too long has waited, too.
	paced := func(what string, people, times int, pace, target time.Duration, do func(person, n int) error) {
		t.Helper()
		took := make([]time.Duration, times)
		var next atomic.Int64
		var failure atomic.Value
		var group sync.WaitGroup
		slowest.Store(0)
		started := time.Now()
		for person := range people {
			group.Go(func() {
				turn := started.Add(pace * time.Duration(person) / time.Duration(people))
				for {
					n := int(next.Add(1)) - 1
					if n >= times {
						return
					}
					begin := time.Now()
					if pace > 0 {
						time.Sleep(time.Until(turn))
						begin, turn = turn, turn.Add(pace)
					}
					if err := do(person, n); err != nil {
						failure.CompareAndSwap(nil, err.Error())
					}
					took[n] = time.Since(begin)
				}
			})
		}
		group.Wait()
		total := time.Since(started)
		if message := failure.Load(); message != nil {
			t.Fatalf("%s: %s", what, message)
		}
		slices.Sort(took)
		at := func(share float64) time.Duration { return took[int(share*float64(times-1))].Round(time.Millisecond) }
		fmt.Fprintf(&results, "| %s | %d | %d | %.0f | %s | %s | %s | %s |\n", what, people, times, float64(times)/total.Seconds(), at(.5), at(.95), at(.99), time.Duration(slowest.Load()).Round(time.Millisecond))
		if target > 0 && at(.95) > target {
			t.Errorf("%s: 95%% within %s, the target is %s", what, at(.95), target)
		}
	}

	measure := func(what string, people, times int, target time.Duration, do func(person, n int) error) {
		t.Helper()
		paced(what, people, times, 0, target, do)
	}
	// Gates are measured twice: at a pace far above that of real gates, where waiting counts, and without a
	// pause, which says how much this machine can do. The second has no target: it differs from machine
	// to machine, and so does how long everybody then waits.
	gates := func(what string, do func(guard, n int) error) {
		t.Helper()
		const calm = 500
		paced(what+", twice a second at each gate", guards, calm, time.Second/2, 300*time.Millisecond, do)
		measure(what+", without a pause", guards, expected-calm, 0, func(guard, n int) error { return do(guard, calm+n) })
	}

	challenges := make([]string, visitors)
	address := func(n int) string { return fmt.Sprintf("visitor%d@blue.example", n) }
	measure("Ask for a code", 20, visitors, 300*time.Millisecond, func(_, n int) error {
		var out struct {
			ID string `json:"challenge_id"`
		}
		err := call(n, http.MethodPost, "/auth/visitor/challenge", object{"tenant": "acme", "type": "email", "value": address(n)}, nil, 201, &out)
		challenges[n] = out.ID
		return err
	})
	codes := codesOf(t, c)
	proofs := make([]string, visitors)
	measure("Enter the code", 20, visitors, 300*time.Millisecond, func(_, n int) error {
		var out struct {
			Token string `json:"verification_token"`
		}
		err := call(n, http.MethodPost, "/auth/visitor/verify", object{"tenant": "acme", "challenge_id": challenges[n], "code": codes[address(n)]}, nil, 200, &out)
		proofs[n] = out.Token
		return err
	})
	start := c.Clock.Now().Add(48 * time.Hour)
	measure("Book a visit", 20, visitors, 500*time.Millisecond, func(_, n int) error {
		return call(n, http.MethodPost, "/public/acme/bookings", object{
			"location_id": c.acme.LocationID, "meeting_employee_id": c.host.EmployeeID, "category_id": category, "purpose": "Delivery",
			"scheduled_start": start, "scheduled_end": start.Add(time.Hour), "document_ids": []string{},
			"visitor": object{"full_name": "Meera Nair", "contact": object{"type": "email", "value": address(n), "verification_token": proofs[n]}},
		}, nil, 201, nil)
	})

	at := func(token, direction string) object {
		return object{"gate_id": c.acme.GateID, "direction": direction, "qr_token": token}
	}
	gates("Scan a code", func(guard, n int) error {
		return call(n, http.MethodPost, "/gate/scan/validate", at(tokens[n], "entry"), teams[guard], 200, nil)
	})
	pass := func(direction string) func(int, int) error {
		return func(guard, n int) error {
			body := at(tokens[n], direction)
			delete(body, "direction")
			return call(n, http.MethodPost, "/gate/"+direction+"/authorize", body, teams[guard], 200, nil)
		}
	}
	gates("Confirm an entry", pass("entry"))
	measure("See who is inside, with 1,500 people", 10, 100, 500*time.Millisecond, func(_, n int) error {
		return call(n, http.MethodGet, "/gate/current-inside", nil, lead, 200, nil)
	})
	measure("Open the emergency register", 10, 50, time.Second, func(_, n int) error {
		return call(n, http.MethodGet, "/gate/emergency-register?location_id="+c.acme.LocationID.String(), nil, lead, 200, nil)
	})
	gates("Confirm an exit", pass("exit"))
	measure("List today's bookings at reception", 10, 100, 500*time.Millisecond, func(_, n int) error {
		return call(n, http.MethodGet, "/reception/bookings", nil, front, 200, nil)
	})
	measure("Compare the last weeks on the first page", 10, 50, 500*time.Millisecond, func(_, n int) error {
		return call(n, http.MethodGet, "/reception/dashboard/comparison", nil, front, 200, nil)
	})
	measure("See a report of 90 days", 4, 20, 3*time.Second, func(_, n int) error {
		return call(n, http.MethodGet, "/admin/reports/visits"+c.days(90, 0), nil, boss, 200, nil)
	})
	// Up to 8,700 rows, whatever the time of day. A file holds 10,000.
	measure("Download 25 days as Excel", 2, 6, 10*time.Second, func(_, n int) error {
		return call(n, http.MethodPost, "/admin/reports/visits/export"+c.days(25, 0), object{"format": "xlsx"}, boss, 200, nil)
	})

	fmt.Println(results.String())
	if path := os.Getenv("GATEPASS_LOAD_RESULTS"); path != "" {
		testkit.Must(t, os.WriteFile(path, []byte(results.String()), 0o600))
	}
}

// codesOf lets the worker send the codes and reads them from the messages.
func codesOf(t *testing.T, c *checkpoint) map[string]string {
	t.Helper()
	c.work(t)
	codes := map[string]string{}
	for _, m := range c.mail.messages {
		for _, word := range strings.FieldsFunc(m.Body, func(r rune) bool { return r < '0' || r > '9' }) {
			if len(word) == 6 {
				codes[m.To] = word
			}
		}
	}
	return codes
}

// fill runs statements about n visits of the example customer, one every step before the given
// time. It skips triggers and foreign keys, which would take many minutes.
func fill(t *testing.T, c *checkpoint, n int, last time.Time, step time.Duration, statements ...string) {
	t.Helper()
	ctx := context.Background()
	testkit.Must(t, pgx.BeginFunc(ctx, c.Owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `CREATE TEMP TABLE v ON COMMIT DROP AS SELECT n, gen_random_uuid() AS visitor, gen_random_uuid() AS booking,
				gen_random_uuid() AS person, gen_random_uuid() AS pass, gen_random_uuid() AS visit, $2::timestamptz - n * $3::interval AS at,
				$4::uuid AS tenant, $5::uuid AS location, $6::uuid AS host, $7::uuid AS gate, $8::uuid AS operator
			FROM generate_series(1, $1::int) n`,
			n, last, step, c.acme.TenantID, c.acme.LocationID, c.host.EmployeeID, c.acme.GateID, c.host.ID)
		if err != nil {
			return err
		}
		for _, sql := range statements {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return fmt.Errorf("%.60s: %w", sql, err)
			}
		}
		return nil
	}))
}

// past is a year with 100,000 visits of 40,000 people.
func past(t *testing.T, c *checkpoint) {
	t.Helper()
	fill(t, c, 100_000, c.Clock.Now().Add(-24*time.Hour), 5*time.Minute,
		`INSERT INTO visitors (id, tenant_id, full_name, location_id, created_at) SELECT visitor, tenant, 'Visitor ' || n, location, at FROM v WHERE n <= 40000`,
		`INSERT INTO visitor_contacts (tenant_id, visitor_id, contact_type, encrypted_value, lookup_hmac)
			SELECT tenant, visitor, 'mobile', sha256(n::text::bytea), sha256(n::text::bytea) FROM v WHERE n <= 40000`,
		`UPDATE v SET visitor = o.visitor FROM v o WHERE v.n > 40000 AND o.n = v.n % 40000 + 1`,
		`INSERT INTO visitor_bookings (id, tenant_id, visitor_id, employee_id, location_id, source, purpose, scheduled_start, scheduled_end, status, submitted_at, decided_at, created_at)
			SELECT booking, tenant, visitor, host, location, 'online', 'Meeting', at, at + interval '1 hour', 'completed', at - interval '1 day', at - interval '20 hours', at - interval '1 day' FROM v`,
		`INSERT INTO booking_visitors (id, tenant_id, booking_id, visitor_id, is_primary, identity_review_status) SELECT person, tenant, booking, visitor, true, 'not_required' FROM v`,
		`INSERT INTO visitor_passes (id, tenant_id, booking_id, booking_visitor_id, pass_number, token_hash, status, valid_from, valid_until)
			SELECT pass, tenant, booking, person, 'OLD-' || n, sha256(('old' || n)::bytea), 'consumed', at, at + interval '1 hour' FROM v`,
		`INSERT INTO visit_sessions (id, tenant_id, booking_id, booking_visitor_id, pass_id, location_id, status, checked_in_at, checked_in_gate_id, checked_out_at, checked_out_gate_id)
			SELECT visit, tenant, booking, person, pass, location, 'checked_out', at, gate, at + interval '50 minutes', gate FROM v`,
		`INSERT INTO gate_events (tenant_id, event_type, direction, decision_code, visit_session_id, booking_id, pass_id, gate_id, operator_user_id, occurred_at)
			SELECT tenant, d, d, 'PASS_VALID', visit, booking, pass, gate, operator, at FROM v, unnest('{entry,exit}'::text[]) d`,
		`INSERT INTO audit_logs (tenant_id, actor_type, action, resource_type, resource_id, created_at) SELECT tenant, 'system', 'visit.entered', 'visit', visit, at FROM v`)
}

// today is a number of approved visits for now. It returns the codes of their passes.
func today(t *testing.T, c *checkpoint, n int) []string {
	t.Helper()
	tokens, hashes := make([]string, n), make([][]byte, n)
	for i := range tokens {
		tokens[i], hashes[i] = secrets.NewTenantToken(c.acme.TenantID)
	}
	_, err := c.Owner.Exec(context.Background(), `CREATE TABLE load_hashes AS SELECT n, hash FROM unnest($1::bytea[]) WITH ORDINALITY h (hash, n)`, hashes)
	testkit.Must(t, err)
	fill(t, c, n, c.Clock.Now(), time.Second,
		`INSERT INTO visitors (id, tenant_id, full_name, location_id) SELECT visitor, tenant, 'Guest ' || n, location FROM v`,
		`INSERT INTO visitor_bookings (id, tenant_id, visitor_id, employee_id, location_id, source, purpose, scheduled_start, scheduled_end, status, submitted_at, decided_at, created_at)
			SELECT booking, tenant, visitor, host, location, 'online', 'Meeting', at, at + interval '1 hour', 'approved', at - interval '1 day', at - interval '20 hours', at - interval '1 day' FROM v`,
		`INSERT INTO booking_visitors (id, tenant_id, booking_id, visitor_id, is_primary, identity_review_status) SELECT person, tenant, booking, visitor, true, 'not_required' FROM v`,
		`INSERT INTO visitor_passes (id, tenant_id, booking_id, booking_visitor_id, pass_number, token_hash, status, valid_from, valid_until)
			SELECT pass, tenant, booking, person, 'NEW-' || n, hash, 'active', at - interval '1 hour', at + interval '2 hours' FROM v JOIN load_hashes USING (n)`,
		`DROP TABLE load_hashes`)
	return tokens
}
