package server_test

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

func layout(changes object) object {
	return object{
		"size": "card", "heading": "Visitor", "color": "#ffcc00", "show_photo": true,
		"details": []string{"organization", "meeting_person"}, "note": "Wear this card.",
	}.with(changes)
}

func design(name string, changes object) object {
	return object{"name": name, "is_default": false, "layout": layout(nil)}.with(changes)
}

type passLink struct {
	Token    string `json:"token"`
	FullName string `json:"full_name"`
	Number   string `json:"number"`
}

// passes are the working passes on the visitor's page.
func (l *lobby) passes(t *testing.T, k ticket) []passLink {
	t.Helper()
	var v struct{ Passes []passLink }
	l.Do(t, http.MethodGet, "/public/bookings/"+k.token, nil).Want(200, "").Decode(&v)
	return v.Passes
}

type openedPass struct {
	State string  `json:"state"`
	Cause *string `json:"revoke_cause"`
	Pass  *struct {
		Number   string    `json:"number"`
		FullName string    `json:"full_name"`
		From     time.Time `json:"valid_from"`
		Until    time.Time `json:"valid_until"`
	} `json:"pass"`
}

func (l *lobby) open(t *testing.T, token string) openedPass {
	t.Helper()
	var v openedPass
	l.Do(t, http.MethodGet, "/public/passes/"+token, nil).Want(200, "").Decode(&v)
	return v
}

// state is the state of a pass for its holder, with the cause if it was withdrawn.
func (l *lobby) state(t *testing.T, token string) string {
	t.Helper()
	v := l.open(t, token)
	if over := v.State == "revoked" || v.State == "expired" || v.State == "closed" || v.State == "left"; over != (v.Pass == nil) {
		t.Errorf("%s: shows %+v", v.State, v.Pass)
	}
	if v.Cause != nil {
		return v.State + " " + *v.Cause
	}
	return v.State
}

type personPass struct {
	ID   uuid.UUID `json:"booking_visitor_id"`
	Name string    `json:"full_name"`
	Pass *struct {
		ID     uuid.UUID `json:"id"`
		Number string    `json:"number"`
		State  string    `json:"state"`
	} `json:"pass"`
	CanIssue bool `json:"can_issue"`
	History  []struct {
		Action string  `json:"action"`
		Number string  `json:"number"`
		Reason *string `json:"reason"`
		By     *string `json:"by"`
	} `json:"history"`
}

func (p personPass) story() string {
	all := []string{}
	for _, h := range p.History {
		all = append(all, h.Action)
	}
	return strings.Join(all, " ")
}

func (l *lobby) holders(t *testing.T, id uuid.UUID) []personPass {
	t.Helper()
	var out struct{ Items []personPass }
	l.Do(t, http.MethodGet, "/reception/bookings/"+id.String()+"/passes", nil, l.front).Want(200, "").Decode(&out)
	return out.Items
}

func (l *lobby) reissue(t *testing.T, as testkit.Option, id, person uuid.UUID, reason any) *testkit.Response {
	t.Helper()
	return l.Do(t, http.MethodPost, "/reception/bookings/"+id.String()+"/passes", object{"booking_visitor_id": person, "reason": reason}, as)
}

func (l *lobby) revoke(t *testing.T, as testkit.Option, pass uuid.UUID) *testkit.Response {
	t.Helper()
	return l.Do(t, http.MethodPost, "/reception/passes/"+pass.String()+"/revoke", object{"reason": "Lost phone"}, as)
}

func (l *lobby) print(t *testing.T, as testkit.Option, pass uuid.UUID, what string) *testkit.Response {
	t.Helper()
	return l.Do(t, http.MethodPost, "/reception/passes/"+pass.String()+"/print", object{"document": what}, as)
}

// identity sets how far the check of everybody's identity document is.
func (l *lobby) identity(t *testing.T, status string) {
	t.Helper()
	_, err := l.Owner.Exec(context.Background(), `UPDATE booking_visitors SET identity_review_status = $1, identity_reviewed_at = now(), identity_reviewed_by = $2`, status, l.host.ID)
	testkit.Must(t, err)
}

// comeIn does what a gate will do: it spends the pass and opens the visit.
func (l *lobby) comeIn(t *testing.T, id uuid.UUID) (ok bool) {
	t.Helper()
	service := &pass.Service{DB: l.App, Box: l.Box, Now: l.Clock.Now}
	testkit.Must(t, l.App.InTenant(context.Background(), l.acme.TenantID, func(q *db.Queries) (err error) {
		ok, err = service.Use(context.Background(), q, l.acme.TenantID, id)
		return err
	}))
	if ok {
		_, err := l.Owner.Exec(context.Background(), `INSERT INTO visit_sessions (tenant_id, booking_id, booking_visitor_id, pass_id, location_id, checked_in_at, checked_in_gate_id)
			SELECT p.tenant_id, p.booking_id, p.booking_visitor_id, p.id, b.location_id, $2, $3 FROM visitor_passes p JOIN visitor_bookings b ON b.id = p.booking_id WHERE p.id = $1`, id, l.Clock.Now(), l.acme.GateID)
		testkit.Must(t, err)
	}
	return ok
}

func TestPassFromApprovalToEntry(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.ticket(t, l.submit(t, l.online(t, "meera@blue.example").with(object{"companions": []object{{"full_name": "Jo Paul"}}})))
	if got := l.passes(t, k); len(got) != 0 {
		t.Fatalf("passes before the approval: %+v", got)
	}
	l.work(t)
	l.mail.take()
	l.approve(t, k.id)
	l.approve(t, k.id) // The same answer again gives no second pass.
	got := l.passes(t, k)
	if len(got) != 2 || got[0].FullName != "Meera Nair" || got[1].FullName != "Jo Paul" || got[0].Token == got[1].Token {
		t.Fatalf("passes %+v", got)
	}
	token := got[0].Token
	opened := l.open(t, token)
	if opened.State != "identity_required" || opened.Pass.FullName != "Meera Nair" || opened.Pass.Number != got[0].Number ||
		!opened.Pass.From.Equal(l.start.Add(-30*time.Minute)) || !opened.Pass.Until.Equal(l.start.Add(90*time.Minute)) {
		t.Fatalf("the holder sees %+v %+v", opened, opened.Pass)
	}

	// The message has a link for each person.
	l.work(t)
	l.mail.mu.Lock()
	body := l.mail.messages[0].Body
	l.mail.mu.Unlock()
	expect(t, "messages", l.mail.take(), "meera: Visit approved at Tenant acme")
	for _, want := range []string{"Pass for Meera Nair: https://visit.example/p#" + token, "Pass for Jo Paul: https://visit.example/p#" + got[1].Token, "See or change the visit: https://visit.example/acme/booking#" + k.token} {
		if !strings.Contains(body, want) {
			t.Errorf("the message has no %q:\n%s", want, body)
		}
	}
	people := l.holders(t, k.id)
	expect(t, "history", people[0].story(), "issued link_sent")
	if by := people[0].History[0].By; by == nil || *by != "ravi" {
		t.Errorf("issued by %v", by)
	}
	actions, contents := auditTrail(t, l.Env, people[0].Pass.ID)
	expect(t, "audit", actions, "pass.issued")
	if strings.Contains(contents, "Meera") || strings.Contains(contents, token) {
		t.Errorf("the audit log holds %s", contents)
	}

	// Only the hash is kept.
	_, secret, _ := strings.Cut(token, ".")
	var stored string
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT (SELECT string_agg(p::text, '') FROM visitor_passes p) || (SELECT string_agg(h::text, '') FROM pass_issuance_history h)
		|| (SELECT string_agg(o::text, '') FROM outbox_events o)`).Scan(&stored))
	if strings.Contains(stored, secret) {
		t.Error("the token is stored readably")
	}

	if l.comeIn(t, people[0].Pass.ID) {
		t.Error("a pass worked before its time")
	}
	l.identity(t, "verified")
	expect(t, "days before", l.state(t, token), "too_early")
	l.Clock.Advance(l.start.Sub(l.Clock.Now()) - 30*time.Minute)
	expect(t, "from half an hour before", l.state(t, token), "ready")
	if !l.comeIn(t, people[0].Pass.ID) {
		t.Fatal("the pass did not work")
	}
	expect(t, "inside", l.state(t, token), "used")
	if l.comeIn(t, people[0].Pass.ID) {
		t.Error("a pass worked twice")
	}
	people = l.holders(t, k.id)
	if people[0].CanIssue || !people[1].CanIssue {
		t.Errorf("new passes possible: %v %v", people[0].CanIssue, people[1].CanIssue)
	}
	l.reissue(t, l.front, k.id, people[0].ID, "Again").Want(409, "VISIT_STARTED")

	// Jo never came. Their pass ends, and the visit does not become a no-show.
	l.Clock.Advance(3 * time.Hour)
	expect(t, "out of time", l.state(t, got[1].Token), "expired")
	expect(t, "still inside", l.state(t, token), "used")
	l.work(t)
	people = l.holders(t, k.id)
	expect(t, "history", people[1].story(), "issued link_sent expired")
	expect(t, "visit while somebody is inside", l.see(t, k.id).Status, "approved")
	l.reissue(t, l.front, k.id, people[1].ID, "Late").Want(409, "BOOKING_CLOSED")
}

func TestOnlyOneUseOfAPassSucceeds(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.arranged(t)
	l.approve(t, k.id)
	l.Clock.Advance(l.start.Sub(l.Clock.Now()))
	id := l.holders(t, k.id)[0].Pass.ID
	service := &pass.Service{DB: l.App, Box: l.Box, Now: l.Clock.Now}
	var used atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 20 {
		wg.Go(func() {
			<-start
			if err := l.App.InTenant(context.Background(), l.acme.TenantID, func(q *db.Queries) error {
				ok, err := service.Use(context.Background(), q, l.acme.TenantID, id)
				if ok {
					used.Add(1)
				}
				return err
			}); err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	if used.Load() != 1 {
		t.Errorf("%d uses succeeded", used.Load())
	}
}

func TestReissueAndRevocation(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.arranged(t)
	l.reissue(t, l.front, k.id, l.holders(t, k.id)[0].ID, nil).Want(409, "BOOKING_NOT_APPROVED")
	l.approve(t, k.id)
	l.work(t)
	l.mail.take()
	first, person := l.passes(t, k)[0], l.holders(t, k.id)[0]
	l.reissue(t, l.front, k.id, person.ID, nil).Want(422, "INVALID_REQUEST")
	l.reissue(t, l.front, k.id, uuid.New(), "x").Want(404, "NOT_FOUND")
	l.reissue(t, l.front, k.id, person.ID, "Sent to the wrong phone").Want(201, "")

	// The old code is dead at once, also for somebody who kept a picture of it.
	second := l.passes(t, k)[0]
	expect(t, "old code", l.state(t, first.Token), "revoked replaced")
	expect(t, "new code", l.state(t, second.Token), "identity_required")
	l.Do(t, http.MethodGet, "/public/passes/"+first.Token+"/pdf", nil).Want(409, "PASS_NOT_ACTIVE")
	l.Clock.Advance(l.start.Sub(l.Clock.Now()))
	if l.comeIn(t, person.Pass.ID) {
		t.Error("a replaced pass worked")
	}
	l.work(t)
	if got := l.mail.take(); !strings.Contains(got, ": New pass for Tenant acme") {
		t.Errorf("messages %q", got)
	}

	now := l.holders(t, k.id)[0]
	if now.Pass.ID == person.Pass.ID || first.Number == second.Number {
		t.Error("the new pass is the old one")
	}
	l.revoke(t, l.front, person.Pass.ID).Want(409, "PASS_NOT_ACTIVE")
	l.Do(t, http.MethodPost, "/reception/passes/"+now.Pass.ID.String()+"/revoke", object{"reason": " "}, l.front).Want(422, "INVALID_REQUEST")
	l.revoke(t, l.front, now.Pass.ID).Want(204, "")
	expect(t, "withdrawn code", l.state(t, second.Token), "revoked staff")
	if body := string(l.Do(t, http.MethodGet, "/public/passes/"+second.Token, nil).Body); strings.Contains(body, "Lost phone") || strings.Contains(body, "Meera") {
		t.Errorf("a withdrawn pass shows %s", body)
	}
	if len(l.passes(t, k)) != 0 {
		t.Error("the visit still shows a withdrawn pass")
	}
	if l.comeIn(t, now.Pass.ID) {
		t.Error("a withdrawn pass worked")
	}
	l.work(t)
	if got := l.mail.take(); !strings.HasSuffix(got, ": Pass withdrawn at Tenant acme") {
		t.Errorf("messages %q", got)
	}
	expect(t, "visit", l.see(t, k.id).Status, "approved")
	l.reissue(t, l.front, k.id, person.ID, "Found the phone").Want(201, "")
	expect(t, "history", l.holders(t, k.id)[0].story(), "issued link_sent revoked reissued link_sent revoked reissued")
	actions, contents := auditTrail(t, l.Env, now.Pass.ID)
	expect(t, "audit", actions, "pass.reissued, pass.revoked")
	if strings.Contains(contents, "phone") {
		t.Errorf("the audit log holds %s", contents)
	}
}

func TestPassesFollowTheVisit(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.arranged(t)
	l.approve(t, k.id)
	first := l.passes(t, k)[0].Token

	// A visitor who moves the visit has no pass until the host agrees again.
	l.byVisitor(t, k, "reschedule", l.at(48*time.Hour)).Want(204, "")
	expect(t, "after a move", l.state(t, first), "revoked moved")
	if len(l.passes(t, k)) != 0 {
		t.Error("an unanswered request has a pass")
	}
	l.approve(t, k.id)
	second := l.passes(t, k)[0].Token
	if second == first {
		t.Error("the moved visit has the old code")
	}
	// A host who moves it agrees at the same time.
	l.Do(t, http.MethodPost, "/employee/bookings/"+k.id.String()+"/reschedule", l.at(26*time.Hour), l.asHost).Want(204, "")
	third := l.open(t, l.passes(t, k)[0].Token)
	expect(t, "after the host moved it", l.state(t, second), "revoked moved")
	if !third.Pass.From.Equal(l.Clock.Now().Add(26*time.Hour - 30*time.Minute)) {
		t.Errorf("valid from %s", third.Pass.From)
	}
	token := l.passes(t, k)[0].Token
	l.byVisitor(t, k, "cancel", object{}).Want(204, "")
	expect(t, "after a cancellation", l.state(t, token), "revoked cancelled")
	person := l.holders(t, k.id)[0]
	l.reissue(t, l.front, k.id, person.ID, "x").Want(409, "BOOKING_NOT_APPROVED")
	if actions, _ := auditTrail(t, l.Env, person.Pass.ID); actions != "pass.issued, pass.revoked" {
		t.Errorf("audit %s", actions)
	}

	// Nobody came: the pass ends with the visit, not before its last minute.
	setPolicy := func(early, grace int, as testkit.Option) *testkit.Response {
		return l.Do(t, http.MethodPut, "/admin/pass-policy", object{"early_entry_minutes": early, "grace_minutes": grace, "late_minutes": 60}, as)
	}
	setPolicy(0, 1441, l.boss).Want(422, "INVALID_REQUEST")
	setPolicy(-1, 0, l.boss).Want(422, "INVALID_REQUEST")
	setPolicy(10, 240, l.front).Want(403, "FORBIDDEN")
	setPolicy(10, 240, l.boss).Want(204, "")
	next := l.arranged(t)
	l.approve(t, next.id)
	token = l.passes(t, next)[0].Token
	if p := l.open(t, token).Pass; !p.From.Equal(l.start.Add(-10*time.Minute)) || !p.Until.Equal(l.start.Add(5*time.Hour)) {
		t.Errorf("valid from %s until %s", p.From, p.Until)
	}
	l.Clock.Advance(l.start.Sub(l.Clock.Now()) + 4*time.Hour)
	l.work(t)
	expect(t, "within the grace period", l.see(t, next.id).Status, "approved")
	l.Clock.Advance(time.Hour)
	l.work(t)
	expect(t, "afterwards", l.see(t, next.id).Status, "no_show")
	expect(t, "pass", l.state(t, token), "expired")
}

func TestPublicPassRevealsLittle(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	globex := l.NewTenant(t, "globex")
	k := l.booked(t)
	l.approve(t, k.id)
	visitorID := l.see(t, k.id).People[0].VisitorID
	l.Do(t, http.MethodPut, "/reception/visitors/"+visitorID.String()+"/photo", photo(t, 64), l.front).Want(204, "")
	l.work(t)
	token := l.passes(t, k)[0].Token
	answer := l.Do(t, http.MethodGet, "/public/passes/"+token, nil).Want(200, "")
	var person uuid.UUID
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT booking_visitor_id FROM visitor_passes`).Scan(&person))
	for _, private := range []string{"blue.example", l.host.Email, "passport", "photo", "document", "http", "new pumps", k.id.String(), person.String(), visitorID.String(), l.holders(t, k.id)[0].Pass.ID.String()} {
		if strings.Contains(strings.ToLower(string(answer.Body)), private) {
			t.Errorf("the public pass shows %q: %s", private, answer.Body)
		}
	}
	expect(t, "cache", answer.Header.Get("Cache-Control"), "no-store")
	file := l.Do(t, http.MethodGet, "/public/passes/"+token+"/pdf", nil).Want(200, "")
	if !strings.HasPrefix(string(file.Body), "%PDF-") || strings.Contains(string(file.Body), "/Subtype /Image") {
		t.Errorf("the file starts with %.20q, or has a photo", file.Body)
	}
	expect(t, "cache", file.Header.Get("Cache-Control"), "no-store")
	expect(t, "name", regexp.MustCompile(`[2-9A-Z]{4}-[2-9A-Z]{4}`).ReplaceAllString(file.Header.Get("Content-Disposition"), "N"), `attachment; filename="visitor-pass-N.pdf"`)

	_, rest, _ := strings.Cut(token, ".")
	for name, wrong := range map[string]string{
		"nonsense": "x", "changed": token[:len(token)-2] + "xx", "a link to a visit": k.token,
		"another tenant": strings.ReplaceAll(globex.TenantID.String(), "-", "") + "." + rest,
	} {
		for _, path := range []string{"", "/pdf"} {
			if r := l.Do(t, http.MethodGet, "/public/passes/"+wrong+path, nil); r.Status != 404 {
				t.Errorf("%s%s: %d", name, path, r.Status)
			}
		}
	}
	l.Do(t, http.MethodGet, "/public/bookings/"+token, nil).Want(404, "NOT_FOUND") // A pass cannot change the visit.
	_, err := l.Owner.Exec(context.Background(), `UPDATE tenants SET status = 'suspended' WHERE id = $1`, l.acme.TenantID)
	testkit.Must(t, err)
	expect(t, "suspended", l.state(t, token), "closed")
}

func TestPassesStayWithinReach(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	plant := add(t, l.Env, l.boss, "/admin/locations", object{"name": "Plant", "company_id": l.acme.CompanyID, "timezone": "Asia/Kolkata"})
	strangers := map[string]testkit.Option{
		"another desk":   l.acme.NewUser(t, "plantdesk", rbac.RoleReception, rbac.Scope{Type: rbac.LocationScope, ID: plant}).SignIn(t),
		"another tenant": l.NewTenant(t, "globex").NewUser(t, "stranger", rbac.RoleTenantAdmin).SignIn(t),
	}
	k := l.arranged(t)
	l.approve(t, k.id)
	person := l.holders(t, k.id)[0]
	for name, as := range strangers {
		t.Run(name, func(t *testing.T) {
			expect(t, "list", l.count(t, "/reception/passes", as), "0")
			l.Do(t, http.MethodGet, "/reception/bookings/"+k.id.String()+"/passes", nil, as).Want(404, "NOT_FOUND")
			l.reissue(t, as, k.id, person.ID, "x").Want(404, "NOT_FOUND")
			l.revoke(t, as, person.Pass.ID).Want(404, "NOT_FOUND")
			l.print(t, as, person.Pass.ID, "pass").Want(404, "NOT_FOUND")
		})
	}
	first := person.Pass.Number
	l.reissue(t, l.front, k.id, person.ID, "x").Want(201, "")
	for query, want := range map[string]string{
		"": "2", "status=active": "1", "status=revoked": "1", "status=expired": "0", "search=meera": "2", "search=MEERA+nair": "2",
		"search=" + strings.ToLower(first): "1", "search=nobody": "0", "search=%25": "0",
	} {
		expect(t, query, l.count(t, "/reception/passes?"+query, l.front), want)
	}
	l.Do(t, http.MethodGet, "/reception/passes?cursor=x", nil, l.front).Want(422, "INVALID_REQUEST")
	l.Clock.Advance(l.start.Sub(l.Clock.Now()) + 2*time.Hour)
	expect(t, "out of time, before the worker looks", l.count(t, "/reception/passes?status=expired", l.front), "1")

	_, err := l.Owner.Exec(context.Background(), `INSERT INTO visitor_passes (tenant_id, booking_id, booking_visitor_id, pass_number, token_hash, valid_from, valid_until, status)
		SELECT tenant_id, booking_id, booking_visitor_id, 'MANY-' || n, sha256(n::text::bytea), valid_from + (n % 7) * interval '1 minute', valid_until, 'expired' FROM visitor_passes, generate_series(1, 60) n WHERE status = 'active'`)
	testkit.Must(t, err)
	seen, cursor := map[string]bool{}, ""
	for {
		var page struct {
			Items      []struct{ Number string }
			NextCursor *string `json:"next_cursor"`
		}
		l.Do(t, http.MethodGet, "/reception/passes?cursor="+cursor, nil, l.front).Want(200, "").Decode(&page)
		for _, item := range page.Items {
			seen[item.Number] = true
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}
	if len(seen) != 62 {
		t.Errorf("%d passes on all pages", len(seen))
	}
}

func TestPrinting(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.arranged(t)
	l.approve(t, k.id)
	id := l.holders(t, k.id)[0].Pass.ID
	l.Do(t, http.MethodPut, "/reception/visitors/"+l.see(t, k.id).People[0].VisitorID.String()+"/photo", photo(t, 64), l.front).Want(204, "")
	hasPhoto := func(r *testkit.Response) bool {
		t.Helper()
		body := string(r.Want(200, "").Body)
		if !strings.HasPrefix(body, "%PDF-") {
			t.Errorf("not a PDF file: %.20q", body)
		}
		return strings.Contains(body, "/Subtype /Image")
	}
	l.print(t, l.front, id, "poster").Want(422, "INVALID_REQUEST")
	l.print(t, l.front, id, "card").Want(409, "IDENTITY_REQUIRED")
	if hasPhoto(l.print(t, l.front, id, "pass")) {
		t.Error("the pass has a photo")
	}
	l.identity(t, "rejected")
	l.print(t, l.front, id, "card").Want(409, "IDENTITY_REQUIRED")
	l.identity(t, "verified")
	if !hasPhoto(l.print(t, l.front, id, "card")) {
		t.Error("the card has no photo")
	}
	expect(t, "history", l.holders(t, k.id)[0].story(), "issued printed printed")
	actions, _ := auditTrail(t, l.Env, id)
	expect(t, "audit", actions, "pass.issued, pass.printed, pass.printed")
	l.revoke(t, l.front, id).Want(204, "")
	l.print(t, l.front, id, "card").Want(409, "PASS_NOT_ACTIVE")
}

func TestPassTemplates(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	type template struct {
		ID        uuid.UUID
		Name      string
		IsDefault bool `json:"is_default"`
		Version   int
	}
	list := func() (all []template) {
		var out struct{ Items []template }
		l.Do(t, http.MethodGet, "/admin/pass-templates", nil, l.boss).Want(200, "").Decode(&out)
		return out.Items
	}
	put := func(id uuid.UUID, body object) *testkit.Response {
		return l.Do(t, http.MethodPut, "/admin/pass-templates/"+id.String(), body, l.boss)
	}
	used := func() (name *string, version *int) {
		testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT t.name, v.version FROM visitor_passes p LEFT JOIN pass_template_versions v ON v.id = p.template_version_id
			LEFT JOIN pass_templates t ON t.id = v.template_id WHERE p.status = 'active'`).Scan(&name, &version))
		return name, version
	}
	k := l.arranged(t)
	l.approve(t, k.id)
	if name, _ := used(); name != nil {
		t.Errorf("without a design, the pass has %s", *name)
	}

	for name, wrong := range map[string]object{
		"color": layout(object{"color": "red"}), "size": layout(object{"size": "poster"}), "no heading": layout(object{"heading": " "}),
		"unknown detail": layout(object{"details": []string{"mobile"}}), "same detail twice": layout(object{"details": []string{"location", "location"}}),
	} {
		if r := l.Do(t, http.MethodPost, "/admin/pass-templates", design("x", object{"layout": wrong}), l.boss); r.Status != 422 {
			t.Errorf("%s: %d", name, r.Status)
		}
	}
	plain := add(t, l.Env, l.boss, "/admin/pass-templates", design("Plain", object{"is_default": true}))
	l.Do(t, http.MethodPost, "/admin/pass-templates", design("plain", nil), l.boss).Want(422, "INVALID_REQUEST")
	loud := add(t, l.Env, l.boss, "/admin/pass-templates", design("Loud", object{"is_default": true}))
	if all := list(); len(all) != 2 || all[0].IsDefault == all[1].IsDefault {
		t.Errorf("designs %+v", all)
	}
	person := l.holders(t, k.id)[0].ID
	l.reissue(t, l.front, k.id, person, "x").Want(201, "")
	if name, version := used(); name == nil || *name != "Loud" || *version != 1 {
		t.Errorf("the pass has %v %v", name, version)
	}

	// A new name is no new version. A new layout is, and the pass keeps its own.
	put(loud, design("Louder", object{"is_default": true})).Want(204, "")
	put(loud, design("Louder", object{"is_default": true, "layout": layout(object{"size": "label", "note": nil})})).Want(204, "")
	put(uuid.New(), design("x", nil)).Want(404, "NOT_FOUND")
	for _, d := range list() {
		if want := map[uuid.UUID]int{plain: 1, loud: 2}[d.ID]; d.Version != want {
			t.Errorf("%s has version %d", d.Name, d.Version)
		}
	}
	if _, version := used(); *version != 1 {
		t.Errorf("the issued pass moved to version %d", *version)
	}
	l.Do(t, http.MethodDelete, "/admin/pass-templates/"+loud.String(), nil, l.boss).Want(204, "")
	put(loud, design("Back", nil)).Want(404, "NOT_FOUND")
	add(t, l.Env, l.boss, "/admin/pass-templates", design("Louder", nil))
	l.identity(t, "verified")
	l.print(t, l.front, l.holders(t, k.id)[0].Pass.ID, "card").Want(200, "")
	l.reissue(t, l.front, k.id, person, "x").Want(201, "")
	if name, _ := used(); name != nil {
		t.Errorf("after the default was deleted, the pass has %s", *name)
	}
	if actions, _ := auditTrail(t, l.Env, loud); actions != "pass_template.created, pass_template.updated, pass_template.updated, pass_template.deleted" {
		t.Errorf("audit %s", actions)
	}

	image := string(l.Do(t, http.MethodPost, "/admin/pass-templates/preview", layout(nil), l.boss).Want(200, "").Body)
	if !strings.HasPrefix(image, "<svg") || strings.Contains(image, "<script") {
		t.Errorf("preview %.80s", image)
	}
	l.Do(t, http.MethodPost, "/admin/pass-templates/preview", layout(object{"color": "red"}), l.boss).Want(422, "INVALID_REQUEST")
	stranger := l.NewTenant(t, "globex").NewUser(t, "stranger", rbac.RoleTenantAdmin).SignIn(t)
	expect(t, "of another tenant", l.count(t, "/admin/pass-templates", stranger), "0")
	l.Do(t, http.MethodPut, "/admin/pass-templates/"+plain.String(), design("Mine", nil), stranger).Want(404, "NOT_FOUND")
	l.Do(t, http.MethodDelete, "/admin/pass-templates/"+plain.String(), nil, stranger).Want(404, "NOT_FOUND")
}

func TestLocationWithVisitsStaysOpen(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.arranged(t)
	l.approve(t, k.id)
	// Nobody works there any more, so only the visit is in the way.
	_, err := l.Owner.Exec(context.Background(), `DELETE FROM employee_location_assignments`)
	testkit.Must(t, err)
	_, err = l.Owner.Exec(context.Background(), `UPDATE buildings SET status = 'inactive'`)
	testkit.Must(t, err)
	shut := func() *testkit.Response {
		return l.Do(t, http.MethodPut, "/admin/locations/"+l.acme.LocationID.String(),
			object{"name": "Main", "company_id": l.acme.CompanyID, "timezone": "Asia/Kolkata", "status": "inactive"}, l.boss)
	}
	if r := shut(); r.Status != 409 || !strings.Contains(string(r.Body), "visits to come") {
		t.Fatalf("closing a location with a visit: %d %s", r.Status, r.Body)
	}
	expect(t, "pass", l.state(t, l.passes(t, k)[0].Token), "identity_required")
	l.byVisitor(t, k, "cancel", object{}).Want(204, "")
	shut().Want(204, "")
}

func TestPublicPassesAreRateLimited(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	for range 1000 {
		l.Do(t, http.MethodGet, "/public/passes/x", nil).Want(404, "NOT_FOUND")
	}
	l.Do(t, http.MethodGet, "/public/passes/x", nil).Want(429, "RATE_LIMITED")
}
