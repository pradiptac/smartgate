package server_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

// checkpoint is a lobby with a guard whose device was approved for the gate.
type checkpoint struct {
	*lobby
	guard testkit.Option
	lead  testkit.Option
}

func newCheckpoint(t *testing.T) *checkpoint {
	t.Helper()
	c := &checkpoint{lobby: newLobby(t)}
	c.guard = c.Lasting(t, c.acme.NewUser(t, "guard", rbac.RoleSecurity, rbac.Scope{Type: rbac.GateScope, ID: c.acme.GateID}).SignIn(t))
	c.lead = c.Lasting(t, c.acme.NewUser(t, "lead", rbac.RoleSecuritySupervisor, rbac.Scope{Type: rbac.LocationScope, ID: c.acme.LocationID}).SignIn(t))
	c.equip(t, c.guard)
	return c
}

// equip gives somebody a device for the gate.
func (c *checkpoint) equip(t *testing.T, who testkit.Option) {
	t.Helper()
	device := registerDevice(t, c.Env, who, c.acme.LocationID)
	c.Do(t, http.MethodPost, "/gate/devices/"+device.ID.String()+"/approve", object{"gate_ids": []uuid.UUID{c.acme.GateID}}, c.lead).Want(204, "")
}

// expected is an approved visit with its pass, at the hour of the visit.
func (c *checkpoint) expected(t *testing.T) (k ticket, token string) {
	t.Helper()
	if !c.start.After(c.Clock.Now()) {
		c.start = c.Clock.Now().Add(72 * time.Hour)
	}
	k = c.arranged(t)
	c.approve(t, k.id)
	c.identity(t, "verified")
	c.Clock.Advance(c.start.Sub(c.Clock.Now()))
	return k, c.passes(t, k)[0].Token
}

// unchecked takes back that reception has seen everybody's documents.
func (c *checkpoint) unchecked(t *testing.T) {
	t.Helper()
	_, err := c.Owner.Exec(context.Background(), `UPDATE booking_visitors SET identity_review_status = 'pending', identity_reviewed_at = NULL, identity_reviewed_by = NULL`)
	testkit.Must(t, err)
}

type seen struct {
	Decision string  `json:"decision"`
	Code     string  `json:"reason_code"`
	Message  *string `json:"message"`
	Location *string `json:"location_name"`
	Visitor  *struct {
		FullName string     `json:"full_name"`
		Host     string     `json:"meeting_person"`
		Number   string     `json:"pass_number"`
		Watch    bool       `json:"watch"`
		InAt     *time.Time `json:"checked_in_at"`
	} `json:"visitor"`
}

func (c *checkpoint) scan(t *testing.T, direction, token string) (s seen) {
	t.Helper()
	c.Clock.Advance(time.Millisecond)
	c.Do(t, http.MethodPost, "/gate/scan/validate", object{"gate_id": c.acme.GateID, "direction": direction, "qr_token": token}, c.guard).Want(200, "").Decode(&s)
	return s
}

func (c *checkpoint) authorize(t *testing.T, as testkit.Option, direction, token, key string) *testkit.Response {
	t.Helper()
	c.Clock.Advance(time.Millisecond) // Two scans never have the same time, so their order is certain.
	return c.Do(t, http.MethodPost, "/gate/"+direction+"/authorize", object{"gate_id": c.acme.GateID, "qr_token": token}, as, idempotencyKey(key))
}

func (c *checkpoint) through(t *testing.T, direction, token string) *testkit.Response {
	t.Helper()
	return c.authorize(t, c.guard, direction, token, uuid.NewString())
}

func (c *checkpoint) exception(t *testing.T, as testkit.Option, body object) *testkit.Response {
	t.Helper()
	return c.Do(t, http.MethodPost, "/gate/manual-exception", object{"gate_id": c.acme.GateID, "reason": "Phone is broken"}.with(body), as, idempotencyKey(uuid.NewString()))
}

type insideList struct {
	Items []struct {
		VisitID  uuid.UUID `json:"visit_id"`
		FullName string    `json:"full_name"`
		Overdue  bool      `json:"overdue"`
	} `json:"items"`
}

func (c *checkpoint) inside(t *testing.T, as testkit.Option) (l insideList) {
	t.Helper()
	c.Do(t, http.MethodGet, "/gate/current-inside", nil, as).Want(200, "").Decode(&l)
	return l
}

// events returns the type and outcome of what happened at gates, the latest first.
func (c *checkpoint) events(t *testing.T, as testkit.Option, query string) string {
	t.Helper()
	var page struct {
		Items []struct {
			Type string `json:"event_type"`
			Code string `json:"reason_code"`
		} `json:"items"`
	}
	c.Do(t, http.MethodGet, "/gate/events"+query, nil, as).Want(200, "").Decode(&page)
	all := make([]string, len(page.Items))
	for i, item := range page.Items {
		all[i] = item.Type + " " + item.Code
	}
	return strings.Join(all, ", ")
}

func (c *checkpoint) scalar(t *testing.T, sql string, args ...any) (n int) {
	t.Helper()
	testkit.Must(t, c.Owner.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

func TestVisitFromEntryToExit(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k, token := c.expected(t)

	// A scan shows the person and changes nothing. The scanner may send the whole address.
	for _, text := range []string{token, "https://visit.example/pass#" + token} {
		s := c.scan(t, "entry", text)
		if s.Decision != "requires_operator_confirmation" || s.Code != "PASS_VALID" || s.Visitor.FullName != "Meera Nair" || s.Visitor.Host != "ravi" {
			t.Fatalf("scan: %+v %+v", s, s.Visitor)
		}
	}
	if n := len(c.inside(t, c.guard).Items); n != 0 {
		t.Fatalf("%d inside after a preview", n)
	}
	expect(t, "leaving first", c.scan(t, "exit", token).Code, "NOT_INSIDE")

	var in struct {
		VisitID  uuid.UUID `json:"visit_id"`
		FullName string    `json:"full_name"`
	}
	c.through(t, "entry", token).Want(200, "").Decode(&in)
	expect(t, "name", in.FullName, "Meera Nair")
	expect(t, "pass", c.state(t, token), "used")
	c.through(t, "entry", token).Want(409, "PASS_ALREADY_USED")
	expect(t, "second scan", c.scan(t, "entry", token).Code, "PASS_ALREADY_USED")
	for name, as := range map[string]testkit.Option{"guard": c.guard, "supervisor": c.lead, "reception": c.front} {
		if l := c.inside(t, as); len(l.Items) != 1 || l.Items[0].VisitID != in.VisitID || l.Items[0].Overdue {
			t.Errorf("%s sees %+v", name, l)
		}
	}
	var own insideList
	c.Do(t, http.MethodGet, "/employee/visitors/inside", nil, c.asHost).Want(200, "").Decode(&own)
	if len(own.Items) != 1 {
		t.Errorf("the host sees %d visitors", len(own.Items))
	}

	// Somebody who stays too long can still leave with the same code.
	c.Clock.Advance(26 * time.Hour)
	c.work(t)
	expect(t, "visit", c.see(t, k.id).Status, "approved")
	if l := c.inside(t, c.guard); !l.Items[0].Overdue {
		t.Error("a visitor who stayed too long is not marked")
	}
	expect(t, "leaving", c.scan(t, "exit", token).Code, "PASS_VALID")
	c.through(t, "exit", token).Want(200, "")
	c.through(t, "exit", token).Want(409, "ALREADY_CHECKED_OUT")
	expect(t, "pass afterwards", c.state(t, token), "left")
	expect(t, "visit afterwards", c.see(t, k.id).Status, "completed")
	if n := len(c.inside(t, c.guard).Items); n != 0 {
		t.Errorf("%d still inside", n)
	}

	expect(t, "events", c.events(t, c.guard, ""),
		"denied ALREADY_CHECKED_OUT, exit PASS_VALID, denied PASS_ALREADY_USED, denied PASS_ALREADY_USED, entry PASS_VALID, denied NOT_INSIDE")
	expect(t, "refusals", c.events(t, c.guard, "?type=denied&gate_id="+c.acme.GateID.String()),
		"denied ALREADY_CHECKED_OUT, denied PASS_ALREADY_USED, denied PASS_ALREADY_USED, denied NOT_INSIDE")
	if n := c.scalar(t, `SELECT count(*) FROM audit_logs WHERE action IN ('visit.checked_in', 'visit.checked_out')`); n != 2 {
		t.Errorf("%d audit entries", n)
	}
	var stored string
	testkit.Must(t, c.Owner.QueryRow(context.Background(), `SELECT (SELECT string_agg(e::text, '') FROM gate_events e) || (SELECT string_agg(a::text, '') FROM audit_logs a)`).Scan(&stored))
	if _, secret, _ := strings.Cut(token, "."); strings.Contains(stored, secret) {
		t.Error("the token is stored")
	}
}

// race sends requests at the same moment and returns how many got each status.
func race(n int, send func(i int) int) map[int]int {
	var mu sync.Mutex
	var wg sync.WaitGroup
	got, start := map[int]int{}, make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			status := send(i)
			mu.Lock()
			defer mu.Unlock()
			got[status]++
		})
	}
	close(start)
	wg.Wait()
	return got
}

func TestSimultaneousScansOpenOneVisit(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	other := c.Lasting(t, c.acme.NewUser(t, "guard2", rbac.RoleSecurity, rbac.Scope{Type: rbac.GateScope, ID: c.acme.GateID}).SignIn(t))
	c.equip(t, other)
	guards := []testkit.Option{c.guard, other}
	for _, direction := range []string{"entry", "exit"} {
		got := race(20, func(i int) int { return c.authorize(t, guards[i%2], direction, token, uuid.NewString()).Status })
		if got[200] != 1 || got[409] != 19 {
			t.Errorf("%s: %v", direction, got)
		}
		if n := c.scalar(t, `SELECT count(*) FROM gate_events WHERE event_type = $1`, direction); n != 1 {
			t.Errorf("%d %s events", n, direction)
		}
	}
	if n := c.scalar(t, `SELECT count(*) FROM visit_sessions`); n != 1 {
		t.Errorf("%d visits", n)
	}
	if n := c.scalar(t, `SELECT count(*) FROM gate_events WHERE event_type = 'denied'`); n != 38 {
		t.Errorf("%d refusals recorded", n)
	}
}

// An entry and a withdrawal of the same pass cannot both succeed.
func TestEntryAgainstWithdrawal(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	for range 5 {
		k := c.arranged(t)
		c.approve(t, k.id)
		c.identity(t, "verified")
		c.Clock.Advance(max(0, c.start.Sub(c.Clock.Now())))
		token, id := c.passes(t, k)[0].Token, c.holders(t, k.id)[0].Pass.ID
		got := race(8, func(i int) int {
			if i%2 == 0 {
				return c.through(t, "entry", token).Status
			}
			return c.revoke(t, c.front, id).Status + 1000
		})
		if got[200]+got[1204] != 1 || got[409]+got[1409] != 7 {
			t.Errorf("%v", got)
		}
	}
}

func TestRepeatedConfirmation(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	key := uuid.NewString()
	got := race(10, func(int) int { return c.authorize(t, c.guard, "entry", token, key).Status })
	if got[200] != 10 {
		t.Errorf("%v", got)
	}
	if n := c.scalar(t, `SELECT count(*) FROM gate_events`); n != 1 {
		t.Errorf("%d events", n)
	}
	c.authorize(t, c.guard, "exit", token, key).Want(422, "IDEMPOTENCY_KEY_REUSED")
	c.authorize(t, c.guard, "exit", token, "short").Want(400, "MALFORMED_REQUEST")
	c.Do(t, http.MethodPost, "/gate/exit/authorize", object{"gate_id": c.acme.GateID, "qr_token": token}, c.guard).Want(400, "MALFORMED_REQUEST")
	if n := len(c.inside(t, c.guard).Items); n != 1 {
		t.Errorf("%d inside", n)
	}
}

func TestEveryRefusal(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k := c.arranged(t)
	c.approve(t, k.id)
	c.identity(t, "verified")
	token := c.passes(t, k)[0].Token
	refused := func(name, code string, shown bool) {
		t.Helper()
		s := c.scan(t, "entry", token)
		if s.Code != code || s.Decision != "denied" || s.Message == nil || (s.Visitor != nil) != shown {
			t.Errorf("%s: %s %s, visitor shown: %v", name, s.Decision, s.Code, s.Visitor != nil)
		}
		c.through(t, "entry", token).Want(409, code)
	}
	set := func(sql string, args ...any) {
		t.Helper()
		_, err := c.Owner.Exec(context.Background(), sql, args...)
		testkit.Must(t, err)
	}
	refused("days before", "PASS_TOO_EARLY", true)
	c.Clock.Advance(c.start.Sub(c.Clock.Now()))
	c.unchecked(t)
	refused("not checked", "IDENTITY_REQUIRED", true)
	c.identity(t, "rejected")
	refused("document refused", "IDENTITY_REJECTED", true)
	c.identity(t, "verified")

	visitorID := c.see(t, k.id).People[0].VisitorID
	set(`INSERT INTO visitor_restrictions (tenant_id, visitor_id, restriction_type, reason, created_by, starts_at) VALUES ($1, $2, 'blocked', 'Secret reason', $3, $4)`,
		c.acme.TenantID, visitorID, c.host.ID, c.Clock.Now().Add(-time.Hour))
	refused("blocked", "VISITOR_RESTRICTED", true)
	set(`UPDATE visitor_restrictions SET restriction_type = 'watch'`)
	if s := c.scan(t, "entry", token); s.Code != "PASS_VALID" || !s.Visitor.Watch {
		t.Errorf("watched: %+v %+v", s, s.Visitor)
	}
	set(`UPDATE visitor_restrictions SET restriction_type = 'blocked', ends_at = $1`, c.Clock.Now())
	if s := c.scan(t, "entry", token); s.Code != "PASS_VALID" || s.Visitor.Watch {
		t.Errorf("after the restriction ended: %+v", s)
	}

	// A pass of another location says where it belongs, and not whose it is.
	set(`WITH l AS (INSERT INTO locations (tenant_id, company_id, name, timezone) VALUES ($1, $2, 'Branch', 'UTC') RETURNING id)
	     INSERT INTO gates (tenant_id, location_id, name, gate_type) SELECT $1, id, 'Back door', 'both' FROM l`, c.acme.TenantID, c.acme.CompanyID)
	var branch, branchLocation uuid.UUID
	testkit.Must(t, c.Owner.QueryRow(context.Background(), `SELECT id, location_id FROM gates WHERE name = 'Back door'`).Scan(&branch, &branchLocation))
	var away seen
	wide := c.Lasting(t, c.acme.NewUser(t, "roving", rbac.RoleSecurity).SignIn(t))
	c.Do(t, http.MethodPost, "/gate/devices/"+registerDevice(t, c.Env, wide, branchLocation).ID.String()+"/approve",
		object{"gate_ids": []uuid.UUID{branch}}, c.boss).Want(204, "")
	c.Do(t, http.MethodPost, "/gate/scan/validate", object{"gate_id": branch, "direction": "entry", "qr_token": token}, wide).Want(200, "").Decode(&away)
	if away.Code != "WRONG_LOCATION" || away.Visitor != nil || away.Location == nil {
		t.Errorf("elsewhere: %+v", away)
	}

	c.revoke(t, c.front, c.holders(t, k.id)[0].Pass.ID).Want(204, "")
	refused("withdrawn", "PASS_REVOKED", true)
	token = "rubbish"
	refused("not a pass", "PASS_UNKNOWN", false)
	other := c.NewTenant(t, "other")
	token = strings.ReplaceAll(other.TenantID.String(), "-", "") + ".abc"
	refused("another tenant", "PASS_UNKNOWN", false)

	_, token = c.expected(t)
	c.Clock.Advance(10 * time.Hour)
	refused("over", "PASS_EXPIRED", true)
	if n := c.scalar(t, `SELECT count(*) FROM visit_sessions`); n != 0 {
		t.Errorf("%d people came in", n)
	}
}

func TestGateNeedsTheRightPersonAndDevice(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	other := c.Lasting(t, c.acme.NewUser(t, "guard2", rbac.RoleSecurity, rbac.Scope{Type: rbac.GateScope, ID: c.acme.GateID}).SignIn(t))
	entry := func(as testkit.Option) *testkit.Response { return c.authorize(t, as, "entry", token, uuid.NewString()) }
	c.authorize(t, c.asHost, "entry", token, uuid.NewString()).Want(403, "FORBIDDEN")
	entry(other).Want(403, "DEVICE_NOT_REGISTERED")
	device := registerDevice(t, c.Env, other, c.acme.LocationID)
	entry(other).Want(403, "DEVICE_PENDING")

	// An approval for one gate is not an approval for another.
	owner := db.New(c.Owner)
	gate, err := owner.InsertGate(context.Background(), db.InsertGateParams{TenantID: c.acme.TenantID, LocationID: c.acme.LocationID, Name: "Side", GateType: "exit"})
	testkit.Must(t, err)
	approve := func(gates ...uuid.UUID) {
		t.Helper()
		c.Do(t, http.MethodPost, "/gate/devices/"+device.ID.String()+"/approve", object{"gate_ids": gates}, c.lead).Want(204, "")
	}
	approve(gate)
	entry(other).Want(403, "DEVICE_NOT_AT_GATE")
	at := object{"gate_id": gate, "direction": "exit", "qr_token": token}
	c.Do(t, http.MethodPost, "/gate/scan/validate", at, other).Want(403, "FORBIDDEN") // Another gate than the guard's own.
	approve(gate, c.acme.GateID)

	var gates struct {
		DeviceStatus *string `json:"device_status"`
		Items        []struct {
			ID      uuid.UUID `json:"id"`
			Allowed bool      `json:"allowed"`
		} `json:"items"`
	}
	c.Do(t, http.MethodGet, "/gate/gates", nil, other).Want(200, "").Decode(&gates)
	if len(gates.Items) != 1 || !gates.Items[0].Allowed || *gates.DeviceStatus != "active" {
		t.Errorf("gates: %+v", gates)
	}
	c.Do(t, http.MethodGet, "/gate/gates", nil, c.lead).Want(200, "").Decode(&gates)
	if len(gates.Items) != 2 || gates.Items[0].Allowed || gates.DeviceStatus != nil {
		t.Errorf("gates of the supervisor: %+v", gates)
	}
	c.Do(t, http.MethodGet, "/gate/gates", nil, c.asHost).Want(403, "FORBIDDEN")

	_, err = c.Owner.Exec(context.Background(), `UPDATE gates SET gate_type = 'exit' WHERE id = $1`, c.acme.GateID)
	testkit.Must(t, err)
	entry(other).Want(409, "GATE_DIRECTION")
	_, err = c.Owner.Exec(context.Background(), `UPDATE gates SET gate_type = 'both', is_active = false WHERE id = $1`, c.acme.GateID)
	testkit.Must(t, err)
	entry(other).Want(409, "GATE_CLOSED")
	_, err = c.Owner.Exec(context.Background(), `UPDATE gates SET is_active = true WHERE id = $1`, c.acme.GateID)
	testkit.Must(t, err)

	c.Do(t, http.MethodPost, "/gate/devices/"+device.ID.String()+"/revoke", nil, c.lead).Want(204, "")
	entry(other).Want(401, "UNAUTHENTICATED")
	c.Do(t, http.MethodPost, "/gate/scan/validate", object{"gate_id": c.acme.GateID, "direction": "sideways", "qr_token": token}, c.guard).Want(422, "INVALID_REQUEST")
	c.Do(t, http.MethodPost, "/gate/scan/validate", object{"gate_id": uuid.New(), "direction": "entry", "qr_token": token}, c.guard).Want(404, "NOT_FOUND")
	entry(c.guard).Want(200, "")
}

func TestExceptionReplacesOnlyTheScan(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k := c.arranged(t)
	c.approve(t, k.id)
	c.identity(t, "verified")
	number := c.holders(t, k.id)[0].Pass.Number
	in := object{"direction": "entry", "pass_number": strings.ToLower(number)}
	c.exception(t, c.guard, in).Want(403, "FORBIDDEN")
	c.exception(t, c.front, in).Want(403, "FORBIDDEN")
	c.exception(t, c.lead, in).Want(403, "DEVICE_NOT_REGISTERED")
	c.equip(t, c.lead)
	c.exception(t, c.lead, in).Want(409, "PASS_TOO_EARLY")
	c.Clock.Advance(c.start.Sub(c.Clock.Now()))
	c.unchecked(t)
	c.exception(t, c.lead, in).Want(409, "IDENTITY_REQUIRED")
	c.identity(t, "verified")
	c.exception(t, c.lead, in.with(object{"reason": "  "})).Want(422, "INVALID_REQUEST")
	c.exception(t, c.lead, object{"direction": "entry", "visit_id": uuid.New()}).Want(422, "INVALID_REQUEST")

	number2 := object{"gate_id": c.acme.GateID, "direction": "entry", "pass_number": number}
	c.Do(t, http.MethodPost, "/gate/scan/validate", number2, c.guard).Want(403, "FORBIDDEN")
	c.Do(t, http.MethodPost, "/gate/scan/validate", number2, c.lead).Want(200, "")
	c.exception(t, c.lead, in).Want(200, "")

	// Somebody saw them leave, or found out later. That needs no device, but a reason.
	visit := c.inside(t, c.guard).Items[0].VisitID
	out := object{"direction": "exit", "visit_id": visit}
	c.exception(t, c.guard, out).Want(403, "FORBIDDEN")
	c.exception(t, c.boss, out.with(object{"reason": ""})).Want(422, "INVALID_REQUEST")
	c.exception(t, c.boss, out.with(object{"visit_id": uuid.New()})).Want(404, "NOT_FOUND")
	got := race(6, func(int) int { return c.exception(t, c.boss, out).Status })
	if got[200] != 1 || got[409] != 5 {
		t.Errorf("%v", got)
	}
	expect(t, "visit", c.see(t, k.id).Status, "completed")
	expect(t, "events", c.events(t, c.lead, "?type=manual_exception"), "manual_exception PASS_VALID, manual_exception PASS_VALID")
	if n := c.scalar(t, `SELECT count(*) FROM visit_sessions WHERE status = 'exception_closed' AND closed_reason = 'Phone is broken'`); n != 1 {
		t.Errorf("%d visits closed by exception", n)
	}
}

func TestStartedVisitCannotChange(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k := c.ticket(t, c.submit(t, c.online(t, "meera@blue.example").with(object{"companions": []object{{"full_name": "Jo Friend"}}})))
	c.work(t)
	c.approve(t, k.id)
	c.identity(t, "verified")
	c.Clock.Advance(c.start.Sub(c.Clock.Now()))
	links := c.passes(t, k)
	c.through(t, "entry", links[0].Token).Want(200, "")
	c.byVisitor(t, k, "cancel", object{}).Want(409, "VISIT_STARTED")
	c.Do(t, http.MethodPost, "/reception/bookings/"+k.id.String()+"/cancel", object{"reason": "No"}, c.front).Want(409, "VISIT_STARTED")

	// One has left while the other can still come: the visit goes on.
	c.through(t, "exit", links[0].Token).Want(200, "")
	expect(t, "one is still awaited", c.see(t, k.id).Status, "approved")
	c.through(t, "entry", links[1].Token).Want(200, "")
	c.Clock.Advance(5 * time.Hour)
	c.work(t)
	expect(t, "one is inside", c.see(t, k.id).Status, "approved")
	c.through(t, "exit", links[1].Token).Want(200, "")
	expect(t, "all have left", c.see(t, k.id).Status, "completed")

	// Whoever does not come does not keep the visit open for ever.
	k = c.ticket(t, c.submit(t, c.online(t, "meera2@blue.example").with(object{
		"scheduled_start": c.Clock.Now().Add(24 * time.Hour), "scheduled_end": c.Clock.Now().Add(25 * time.Hour), "companions": []object{{"full_name": "Jo Friend"}},
	})))
	c.work(t)
	c.approve(t, k.id)
	c.identity(t, "verified")
	c.Clock.Advance(24 * time.Hour)
	links = c.passes(t, k)
	c.through(t, "entry", links[0].Token).Want(200, "")
	c.through(t, "exit", links[0].Token).Want(200, "")
	c.Clock.Advance(6 * time.Hour)
	c.work(t)
	expect(t, "after closing time", c.see(t, k.id).Status, "completed")
}

func TestRestrictionList(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k, token := c.expected(t)
	visitorID := c.see(t, k.id).People[0].VisitorID
	restrict := func(as testkit.Option, body object) *testkit.Response {
		return c.Do(t, http.MethodPost, "/admin/restrictions", object{"type": "blocked", "reason": "Threatened staff"}.with(body), as)
	}
	restrict(c.front, object{"visitor_id": visitorID}).Want(403, "FORBIDDEN")
	c.Do(t, http.MethodGet, "/admin/restrictions", nil, c.front).Want(403, "FORBIDDEN")
	restrict(c.boss, object{}).Want(422, "INVALID_REQUEST")
	restrict(c.boss, object{"visitor_id": visitorID, "email": "x@blue.example"}).Want(422, "INVALID_REQUEST")
	restrict(c.boss, object{"visitor_id": visitorID, "reason": ""}).Want(422, "INVALID_REQUEST")
	restrict(c.boss, object{"visitor_id": uuid.New()}).Want(404, "NOT_FOUND")
	restrict(c.boss, object{"visitor_id": visitorID, "ends_at": c.Clock.Now()}).Want(422, "INVALID_REQUEST")

	c.mail.take()
	var entry struct {
		ID     uuid.UUID `json:"id"`
		Passes int       `json:"passes_withdrawn"`
	}
	restrict(c.boss, object{"visitor_id": visitorID}).Want(201, "").Decode(&entry)
	if entry.Passes != 1 {
		t.Errorf("%d passes withdrawn", entry.Passes)
	}
	expect(t, "pass", c.state(t, token), "revoked staff")
	c.through(t, "entry", token).Want(409, "VISITOR_RESTRICTED")
	c.reissue(t, c.front, k.id, c.holders(t, k.id)[0].ID, "Again").Want(409, "VISITOR_RESTRICTED")
	r := c.Do(t, http.MethodPost, "/reception/walk-ins", c.walkIn(visitorID), c.front).Want(409, "VISITOR_RESTRICTED")
	if strings.Contains(string(r.Body), "Threatened") {
		t.Error("reception reads the reason")
	}
	var person struct{ Restriction *string }
	r = c.Do(t, http.MethodGet, "/reception/visitors/"+visitorID.String(), nil, c.front).Want(200, "")
	r.Decode(&person)
	if person.Restriction == nil || *person.Restriction != "blocked" || strings.Contains(string(r.Body), "Threatened") {
		t.Errorf("visitor: %s", r.Body)
	}

	c.Do(t, http.MethodPost, "/admin/restrictions/"+entry.ID.String()+"/lift", nil, c.front).Want(403, "FORBIDDEN")
	c.Do(t, http.MethodPost, "/admin/restrictions/"+entry.ID.String()+"/lift", nil, c.boss).Want(204, "")
	c.Do(t, http.MethodPost, "/admin/restrictions/"+entry.ID.String()+"/lift", nil, c.boss).Want(404, "NOT_FOUND")
	c.reissue(t, c.front, k.id, c.holders(t, k.id)[0].ID, "Again").Want(201, "")

	// A contact is enough for somebody who has never been here.
	restrict(c.boss, object{"email": "Trouble@Blue.example"}).Want(201, "")
	c.Clock.Advance(time.Minute)
	c.start = c.Clock.Now().Add(72 * time.Hour)
	r = c.submit(t, c.online(t, "trouble@blue.example")).Want(403, "BOOKING_NOT_POSSIBLE")
	if strings.Contains(strings.ToLower(string(r.Body)), "restrict") {
		t.Error("the visitor hears about the list")
	}
	c.submit(t, c.online(t, "friend@blue.example")).Want(201, "")
	list := func(query string) (n int) {
		var page struct{ Items []struct{ Contact *string } }
		c.Do(t, http.MethodGet, "/admin/restrictions"+query, nil, c.boss).Want(200, "").Decode(&page)
		return len(page.Items)
	}
	if now, all := list(""), list("?include_past=true"); now != 1 || all != 2 {
		t.Errorf("%d entries now, %d in all", now, all)
	}
	if n := c.scalar(t, `SELECT count(*) FROM visitor_restrictions r WHERE r::text ILIKE '%trouble@blue%'`); n != 0 {
		t.Error("the contact is stored readably")
	}
}

// Somebody who is put on the list while they wait for an answer is not let in by it.
func TestRestrictedVisitIsNotApproved(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k := c.arranged(t)
	c.Do(t, http.MethodPost, "/admin/restrictions", object{"type": "blocked", "reason": "x", "visitor_id": c.see(t, k.id).People[0].VisitorID}, c.boss).Want(201, "")
	c.answer(t, c.asHost, "employee", k.id, "approve", object{}).Want(409, "VISITOR_RESTRICTED")
	c.answer(t, c.asHost, "employee", k.id, "reject", object{"comment": "Sorry"}).Want(204, "")
}

// Nobody is locked in: a restriction stops people on their way in only.
func TestRestrictedVisitorCanLeave(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	c.Do(t, http.MethodPost, "/admin/restrictions", object{"type": "blocked", "reason": "x", "visitor_id": c.see(t, k.id).People[0].VisitorID}, c.boss).Want(201, "")
	expect(t, "leaving", c.scan(t, "exit", token).Code, "PASS_VALID")
	c.through(t, "exit", token).Want(200, "")
	expect(t, "visit", c.see(t, k.id).Status, "completed")
}

func TestEmergencyRegister(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	type place struct {
		Name   string `json:"name"`
		People []struct {
			FullName string `json:"full_name"`
			Host     string `json:"meeting_person"`
			Gate     string `json:"gate_name"`
		} `json:"people"`
	}
	read := func(as testkit.Option) []place {
		t.Helper()
		var out struct{ Locations []place }
		c.Do(t, http.MethodGet, "/gate/emergency-register", nil, as).Want(200, "").Decode(&out)
		return out.Locations
	}
	c.Do(t, http.MethodGet, "/gate/emergency-register", nil, c.asHost).Want(403, "FORBIDDEN")
	if l := read(c.guard); len(l) != 1 || len(l[0].People) != 0 {
		t.Errorf("an empty building: %+v", l)
	}
	c.through(t, "entry", token).Want(200, "")
	for _, as := range []testkit.Option{c.guard, c.guard, c.lead, c.front, c.boss} {
		if l := read(as); len(l) != 1 || len(l[0].People) != 1 || l[0].People[0].FullName != "Meera Nair" || l[0].People[0].Host != "ravi" {
			t.Errorf("register: %+v", l)
		}
	}
	// Three openings by the guard are one entry, and one each for the others.
	if n := c.scalar(t, `SELECT count(*) FROM audit_logs WHERE action = 'emergency.register_opened'`); n != 4 {
		t.Errorf("%d audit entries", n)
	}
}

func TestToday(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	read := func() string {
		t.Helper()
		var n struct {
			Expected, Unanswered, Inside, Overdue int
			Identity                              int `json:"identity_open"`
		}
		c.Do(t, http.MethodGet, "/reception/dashboard?location_id="+c.acme.LocationID.String(), nil, c.front).Want(200, "").Decode(&n)
		return fmt.Sprintf("expected %d, documents %d, unanswered %d, inside %d, overdue %d", n.Expected, n.Identity, n.Unanswered, n.Inside, n.Overdue)
	}
	k := c.arranged(t)
	c.identity(t, "verified")
	expect(t, "request", read(), "expected 0, documents 0, unanswered 1, inside 0, overdue 0")
	c.approve(t, k.id)
	expect(t, "days before", read(), "expected 0, documents 0, unanswered 0, inside 0, overdue 0")
	c.Clock.Advance(c.start.Sub(c.Clock.Now()))
	c.unchecked(t)
	expect(t, "the day", read(), "expected 1, documents 1, unanswered 0, inside 0, overdue 0")
	c.identity(t, "verified")
	c.through(t, "entry", c.passes(t, k)[0].Token).Want(200, "")
	expect(t, "inside", read(), "expected 0, documents 0, unanswered 0, inside 1, overdue 0")
	c.Clock.Advance(20 * time.Hour)
	expect(t, "too long", read(), "expected 0, documents 0, unanswered 0, inside 1, overdue 1")
	c.Do(t, http.MethodGet, "/reception/dashboard", nil, c.asHost).Want(403, "FORBIDDEN")
	c.Do(t, http.MethodGet, "/reception/dashboard?location_id=x", nil, c.front).Want(422, "INVALID_REQUEST")
}

// The numbers of a moment say nothing about how busy a place is, so 4 weeks are compared.
func TestComparison(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	read := func(where string) string {
		t.Helper()
		type number struct{ Recent, Before *int }
		var n struct{ Expected, Requests, Entries number }
		c.Do(t, http.MethodGet, "/reception/dashboard/comparison"+where, nil, c.front).Want(200, "").Decode(&n)
		show := func(n number) string {
			if n.Before == nil {
				return fmt.Sprintf("%d", *n.Recent)
			}
			return fmt.Sprintf("%d after %d", *n.Recent, *n.Before)
		}
		return "expected " + show(n.Expected) + ", requests " + show(n.Requests) + ", entries " + show(n.Entries)
	}
	const week = 7 * 24 * time.Hour
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	c.through(t, "exit", token).Want(200, "")
	_, err := c.Owner.Exec(t.Context(), `UPDATE locations SET created_at = $1`, c.Clock.Now().Add(-week))
	testkit.Must(t, err)
	expect(t, "a new place", read(""), "expected 1, requests 1, entries 1")
	c.Clock.Advance(5 * week)
	c.expected(t) // Approved, but nobody comes.
	expect(t, "still new", read(""), "expected 1, requests 1, entries 0")
	c.Clock.Advance(2 * week)
	expect(t, "eight weeks", read("?location_id="+c.acme.LocationID.String()), "expected 1 after 1, requests 1 after 1, entries 0 after 1")
	expect(t, "another place", read("?location_id="+uuid.NewString()), "expected 0, requests 0, entries 0")
	c.Clock.Advance(2 * week)
	expect(t, "later", read(""), "expected 0 after 1, requests 0 after 1, entries 0 after 0")
	_, err = c.Owner.Exec(t.Context(), `UPDATE visitor_bookings SET source = 'invitation'`)
	testkit.Must(t, err)
	expect(t, "nobody has to answer an invitation", read(""), "expected 0 after 1, requests 0 after 0, entries 0 after 0")
	c.Do(t, http.MethodGet, "/reception/dashboard/comparison", nil, c.asHost).Want(403, "FORBIDDEN")
	c.Do(t, http.MethodGet, "/reception/dashboard/comparison?location_id=x", nil, c.front).Want(422, "INVALID_REQUEST")
}

func TestGatesOfAnotherTenant(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	visit := c.inside(t, c.guard).Items[0].VisitID
	other := c.NewTenant(t, "other")
	boss := c.Lasting(t, other.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t))
	c.Do(t, http.MethodPost, "/gate/devices/"+registerDevice(t, c.Env, boss, other.LocationID).ID.String()+"/approve", object{"gate_ids": []uuid.UUID{other.GateID}}, boss).Want(204, "")
	var s seen
	c.Do(t, http.MethodPost, "/gate/scan/validate", object{"gate_id": other.GateID, "direction": "exit", "qr_token": token}, boss).Want(200, "").Decode(&s)
	expect(t, "scan", s.Code, "PASS_UNKNOWN")
	c.exception(t, boss, object{"direction": "exit", "visit_id": visit}).Want(404, "NOT_FOUND")
	c.exception(t, boss, object{"direction": "exit", "visit_id": visit, "gate_id": other.GateID}).Want(404, "NOT_FOUND")
	if n := len(c.inside(t, boss).Items); n != 0 {
		t.Errorf("another tenant sees %d visitors", n)
	}
	expect(t, "events", c.events(t, boss, ""), "denied PASS_UNKNOWN")
}

// A browser keeps its registration in a cookie, which scripts cannot read.
func TestBrowserAsAGateDevice(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	desk := c.acme.NewUser(t, "desk", rbac.RoleSecurity, rbac.Scope{Type: rbac.GateScope, ID: c.acme.GateID})
	login := loginBody("acme", desk.Email, testkit.Password)
	login["client_type"] = "web"
	var session testkit.Session
	c.Do(t, http.MethodPost, "/auth/login", login).Want(200, "").Decode(&session)
	var device struct {
		ID    uuid.UUID `json:"id"`
		Token *string   `json:"device_token"`
	}
	r := c.Do(t, http.MethodPost, "/gate/devices/register", object{"name": "Front desk", "platform": "web", "location_id": c.acme.LocationID}, testkit.Bearer(session.AccessToken)).Want(201, "")
	r.Decode(&device)
	if device.Token != nil || len(r.Cookies) != 1 || !r.Cookies[0].HttpOnly || r.Cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("%s %+v", r.Body, r.Cookies)
	}
	c.Do(t, http.MethodPost, "/gate/devices/"+device.ID.String()+"/approve", object{"gate_ids": []uuid.UUID{c.acme.GateID}}, c.lead).Want(204, "")
	c.Do(t, http.MethodPost, "/auth/login", login, func(q *http.Request) { q.AddCookie(r.Cookies[0]) }).Want(200, "").Decode(&session)
	var gates struct {
		DeviceStatus *string `json:"device_status"`
	}
	c.Do(t, http.MethodGet, "/gate/gates", nil, testkit.Bearer(session.AccessToken)).Want(200, "").Decode(&gates)
	if gates.DeviceStatus == nil || *gates.DeviceStatus != "active" {
		t.Error("the browser was not recognized")
	}
}

func TestScansAreRateLimited(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	var limited atomic.Bool
	body := object{"gate_id": c.acme.GateID, "direction": "entry", "qr_token": "x"}
	for range 310 {
		if c.Do(t, http.MethodPost, "/gate/scan/validate", body, c.guard).Status == 429 {
			limited.Store(true)
			break
		}
	}
	if !limited.Load() {
		t.Error("scans are not limited")
	}
}

func TestVisitsAreFoundByContactAndPass(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k := c.arranged(t)
	c.approve(t, k.id)
	number := c.holders(t, k.id)[0].Pass.Number
	for search, want := range map[string]int{"98765+43210": 1, "%2B919876543210": 1, "9876500000": 0, strings.ToLower(number): 1, "nobody@blue.example": 0, "Meera": 1} {
		var page struct{ Items []struct{ ID uuid.UUID } }
		c.Do(t, http.MethodGet, "/reception/bookings?search="+search, nil, c.front).Want(200, "").Decode(&page)
		if len(page.Items) != want {
			t.Errorf("%s found %d", search, len(page.Items))
		}
	}
}
