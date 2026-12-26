package server_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/dataexport"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/malware"
	"github.com/pradiptac/smartgate/backend/internal/notification"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

// letterbox keeps the messages that the worker sends.
type letterbox struct {
	mu       sync.Mutex
	messages []notification.Message
	// down is what sending answers while the provider is out of order.
	down error
}

func (l *letterbox) Provider() string { return "test" }

func (l *letterbox) Send(_ context.Context, m notification.Message) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.down != nil {
		return "", l.down
	}
	l.messages = append(l.messages, m)
	return "", nil
}

// take returns "recipient: subject" of the messages since the last call, in order of both.
func (l *letterbox) take() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	all := []string{}
	for _, m := range l.messages {
		name, _, _ := strings.Cut(m.To, "@")
		all = append(all, name+": "+m.Subject)
	}
	l.messages = nil
	slices.Sort(all)
	return strings.Join(all, "; ")
}

// lobby is a tenant with one meeting person, a receptionist and an administrator.
type lobby struct {
	*testkit.Env
	acme   *testkit.Tenant
	host   *testkit.User
	asHost testkit.Option
	front  testkit.Option
	boss   testkit.Option
	mail   *letterbox
	phones *fakePhones
	start  time.Time
}

func newLobby(t *testing.T) *lobby {
	t.Helper()
	e := testkit.New(t)
	l := &lobby{Env: e, acme: e.NewTenant(t, "acme"), mail: &letterbox{}, phones: &fakePhones{}, start: e.Clock.Now().Add(72 * time.Hour)}
	l.host = l.colleague(t, "ravi")
	l.asHost = e.Lasting(t, l.host.SignIn(t))
	l.front = e.Lasting(t, desk(t, l.acme, "front"))
	l.boss = e.Lasting(t, l.acme.NewUser(t, "boss", rbac.RoleTenantAdmin).SignIn(t))
	l.work(t)
	l.mail.take() // The invitation of the first administrator.
	return l
}

// colleague is somebody whom visitors can choose at the main location.
func (l *lobby) colleague(t *testing.T, name string) *testkit.User {
	t.Helper()
	u := l.acme.NewUser(t, name, rbac.RoleEmployee)
	_, err := l.Owner.Exec(context.Background(), `INSERT INTO employee_location_assignments (tenant_id, employee_id, location_id, is_primary) VALUES ($1, $2, $3, true)`,
		l.acme.TenantID, u.EmployeeID, l.acme.LocationID)
	testkit.Must(t, err)
	return u
}

// work lets the worker do everything that is due, and expects that nothing fails.
func (l *lobby) work(t *testing.T) {
	t.Helper()
	l.tryWork(t, l.service())
	var failed string
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT coalesce(string_agg(event_type || ': ' || last_error, '; '), '') FROM outbox_events WHERE last_error <> 'expired'`).Scan(&failed))
	if failed != "" {
		t.Errorf("events failed: %s", failed)
	}
}

func (l *lobby) service() *notification.Service {
	return &notification.Service{
		DB: l.Worker, Email: l.mail, SMS: l.mail, AdminWebURL: "https://staff.example", VisitorWebURL: "https://visit.example", Box: l.Box,
		Visitors: &visitor.Service{DB: l.Worker, Box: l.Box, Region: "IN", Now: l.Clock.Now}, Now: l.Clock.Now, Phones: l.phones,
	}
}

func (l *lobby) tryWork(t *testing.T, service *notification.Service) {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	due := func() time.Time { return l.Clock.Now().Add(time.Minute) }
	handlers := service.Handlers()
	maps.Copy(handlers, service.AlarmHandlers())
	maps.Copy(handlers, (&booking.Worker{DB: l.Worker, Box: l.Box, Passes: &pass.Service{DB: l.Worker, Box: l.Box, Now: l.Clock.Now}, Now: l.Clock.Now}).Handlers())
	maps.Copy(handlers, (&document.Worker{DB: l.Worker, Box: l.Box, Store: l.Store, Scanner: malware.Development{}, Log: log, Now: l.Clock.Now}).Handlers())
	maps.Copy(handlers, (&dataexport.Worker{DB: l.Worker, Box: l.Box, Store: l.Store, Log: log, Now: l.Clock.Now}).Handlers())
	worker := &outbox.Worker{DB: l.Worker, Box: l.Box, Handlers: handlers, Log: log, Now: due, Timeout: document.HandlerTimeout}
	for {
		n, err := worker.RunOnce(context.Background())
		testkit.Must(t, err)
		if n == 0 {
			break
		}
	}
}

// online is a booking as the web app sends it, with a document that is still in quarantine.
func (l *lobby) online(t *testing.T, address string) object {
	t.Helper()
	token := verifyContact(t, l.Env, l.acme, "email", address)
	return object{
		"location_id": l.acme.LocationID, "meeting_employee_id": l.host.EmployeeID, "purpose": "Demo of new pumps",
		"scheduled_start": l.start, "scheduled_end": l.start.Add(time.Hour), "document_ids": []uuid.UUID{l.prove(t, token)},
		"visitor": object{"full_name": "Meera Nair", "organization_name": "Blue Tools", "contact": object{"type": "email", "value": address, "verification_token": token}},
	}
}

// prove uploads an identity document for a verified contact.
func (l *lobby) prove(t *testing.T, token string) uuid.UUID {
	t.Helper()
	var u upload
	l.Do(t, http.MethodPost, "/public/acme/documents/presign", passport(len(cleanPDF)).with(object{"verification_token": token})).Want(201, "").Decode(&u)
	send(t, u, cleanPDF)
	l.Do(t, http.MethodPost, "/public/acme/documents/"+u.ID.String()+"/complete", object{"verification_token": token}).Want(200, "")
	return u.ID
}

func (l *lobby) submit(t *testing.T, body object, options ...testkit.Option) *testkit.Response {
	t.Helper()
	return l.Do(t, http.MethodPost, "/public/acme/bookings", body, options...)
}

type ticket struct {
	token string
	id    uuid.UUID
}

func (l *lobby) ticket(t *testing.T, r *testkit.Response) ticket {
	t.Helper()
	var out struct {
		Token string `json:"public_token"`
	}
	r.Want(201, "").Decode(&out)
	k := ticket{token: out.Token}
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT id FROM visitor_bookings WHERE public_token_hash = sha256(convert_to($1, 'UTF8'))`, out.Token).Scan(&k.id))
	return k
}

// booked is a request that waits for the host.
func (l *lobby) booked(t *testing.T) ticket {
	t.Helper()
	return l.ticket(t, l.submit(t, l.online(t, "meera"+uuid.NewString()[:8]+"@blue.example")))
}

// arranged is a request that reception entered for a visitor who called.
func (l *lobby) arranged(t *testing.T) ticket {
	t.Helper()
	visitorID := add(t, l.Env, l.front, "/reception/visitors", object{"full_name": "Meera Nair", "mobile": "98765 43210", "location_id": l.acme.LocationID})
	body := l.walkIn(visitorID).with(object{"scheduled_start": l.start, "scheduled_end": l.start.Add(time.Hour)})
	k := ticket{id: add(t, l.Env, l.front, "/reception/walk-ins", body)}
	k.token, _ = booking.LinkToken(l.Box, l.acme.TenantID, k.id)
	return k
}

type bookingView struct {
	ID     uuid.UUID `json:"id"`
	Status string    `json:"status"`
	Source string    `json:"source"`
	Start  time.Time `json:"scheduled_start"`
	People []struct {
		VisitorID uuid.UUID `json:"visitor_id"`
		FullName  string    `json:"full_name"`
		Identity  string    `json:"identity_status"`
	} `json:"people"`
	Request *struct {
		ID    uuid.UUID `json:"id"`
		Moved *struct {
			By string `json:"by"`
		} `json:"moved"`
	} `json:"request"`
	NeedsFallback bool `json:"needs_fallback"`
	Decision      *struct {
		Decision   string  `json:"decision"`
		Comment    *string `json:"comment"`
		DecidedBy  string  `json:"decided_by"`
		IsOverride bool    `json:"is_override"`
	} `json:"decision"`
	History []struct {
		To string `json:"to_status"`
	} `json:"history"`
}

func (l *lobby) see(t *testing.T, id uuid.UUID) bookingView {
	t.Helper()
	var v bookingView
	l.Do(t, http.MethodGet, "/reception/bookings/"+id.String(), nil, l.front).Want(200, "").Decode(&v)
	return v
}

func (l *lobby) history(t *testing.T, id uuid.UUID) string {
	t.Helper()
	all := []string{}
	for _, h := range l.see(t, id).History {
		all = append(all, h.To)
	}
	return strings.Join(all, " ")
}

// request is the ID of the open question, or of the last one.
func (l *lobby) request(t *testing.T, id uuid.UUID) (request uuid.UUID) {
	t.Helper()
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT id FROM booking_approvals WHERE booking_id = $1 ORDER BY (decision = 'pending') DESC, created_at DESC, decided_at DESC LIMIT 1`, id).Scan(&request))
	return request
}

func (l *lobby) answer(t *testing.T, as testkit.Option, who string, id uuid.UUID, action string, changes object) *testkit.Response {
	t.Helper()
	return l.Do(t, http.MethodPost, "/"+who+"/bookings/"+id.String()+"/"+action, object{"request_id": l.request(t, id)}.with(changes), as)
}

func (l *lobby) approve(t *testing.T, id uuid.UUID) {
	t.Helper()
	l.answer(t, l.asHost, "employee", id, "approve", nil).Want(204, "")
}

type followView struct {
	Status     string  `json:"status"`
	Comment    *string `json:"comment"`
	People     int     `json:"people"`
	Changeable bool    `json:"changeable"`
	Identity   struct {
		State  string  `json:"state"`
		Reason *string `json:"reason"`
	} `json:"identity"`
	Notice *struct {
		Version int `json:"version"`
	} `json:"privacy_notice"`
}

func (l *lobby) follow(t *testing.T, k ticket) followView {
	t.Helper()
	var v followView
	l.Do(t, http.MethodGet, "/public/bookings/"+k.token, nil).Want(200, "").Decode(&v)
	return v
}

func (l *lobby) byVisitor(t *testing.T, k ticket, action string, body object) *testkit.Response {
	t.Helper()
	return l.Do(t, http.MethodPost, "/public/bookings/"+k.token+"/"+action, body)
}

func (l *lobby) at(ahead time.Duration) object {
	start := l.Clock.Now().Add(ahead)
	return object{"scheduled_start": start, "scheduled_end": start.Add(time.Hour)}
}

func idempotencyKey(key string) testkit.Option {
	return func(r *http.Request) { r.Header.Set("Idempotency-Key", key) }
}

func TestBookingFromRequestToApproval(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	body := l.online(t, "meera@blue.example").with(object{"companions": []object{{"full_name": "Jo Paul"}}})
	k := l.ticket(t, l.submit(t, body))
	l.submit(t, body).Want(422, "CONTACT_NOT_VERIFIED") // The verification works once.
	if v := l.follow(t, k); v.Status != "pending_approval" || v.People != 2 || !v.Changeable || v.Identity.State != "checking" {
		t.Fatalf("the visitor sees %+v", v)
	}
	l.work(t)
	expect(t, "messages", l.mail.take(), "meera: Visit requested at Tenant acme; meera: Your verification code for Tenant acme; ravi: Visit request from Meera Nair")
	expect(t, "identity", l.follow(t, k).Identity.State, "waiting")

	expect(t, "pending", l.count(t, "/employee/bookings/pending", l.asHost), "1")
	expect(t, "upcoming", l.count(t, "/employee/visitors/upcoming", l.asHost), "0")
	l.answer(t, l.asHost, "employee", k.id, "approve", object{"comment": "Use gate 2"}).Want(204, "")
	l.approve(t, k.id) // The same answer again changes nothing.
	expect(t, "pending", l.count(t, "/employee/bookings/pending", l.asHost), "0")
	expect(t, "upcoming", l.count(t, "/employee/visitors/upcoming", l.asHost), "1")
	expect(t, "all", l.count(t, "/employee/bookings", l.asHost), "1")
	if v := l.follow(t, k); v.Status != "approved" || *v.Comment != "Use gate 2" {
		t.Errorf("the visitor sees %+v", v)
	}
	var detail bookingView
	l.Do(t, http.MethodGet, "/employee/bookings/"+k.id.String(), nil, l.asHost).Want(200, "").Decode(&detail)
	if detail.Decision.DecidedBy != "ravi" || detail.Decision.IsOverride || detail.Request != nil || detail.Source != "online" {
		t.Errorf("the host sees %+v", detail)
	}
	expect(t, "history", l.history(t, k.id), "pending_approval approved")
	actions, contents := auditTrail(t, l.Env, k.id)
	expect(t, "audit", actions, "booking.created, booking.approved")
	if strings.Contains(contents, "Meera") || strings.Contains(contents, "gate 2") || strings.Contains(contents, k.token) {
		t.Errorf("the audit log holds personal details: %s", contents)
	}

	// The visitor became a record of the register, with a verified contact and the document.
	v := getVisitor(t, l.Env, l.front, detail.People[0].VisitorID)
	if v.Email == nil || v.Email.VerifiedAt == nil || *v.Organization != "Blue Tools" {
		t.Errorf("registered %+v", v)
	}
	l.work(t)
	expect(t, "messages", l.mail.take(), "meera: Visit approved at Tenant acme")
	l.Clock.Advance(49 * time.Hour)
	l.work(t)
	expect(t, "a day before", l.mail.take(), "meera: Your visit to Tenant acme")
}

func (l *lobby) count(t *testing.T, path string, as testkit.Option) string {
	t.Helper()
	var page struct{ Items []any }
	l.Do(t, http.MethodGet, path, nil, as).Want(200, "").Decode(&page)
	return fmt.Sprint(len(page.Items))
}

func TestEveryTransition(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	// Each state is reached the way people reach it.
	states := map[string]func(k ticket){
		"pending_approval": func(ticket) {},
		"approved":         func(k ticket) { l.approve(t, k.id) },
		"rejected": func(k ticket) {
			l.answer(t, l.asHost, "employee", k.id, "reject", object{"comment": "Not needed"}).Want(204, "")
		},
		"cancelled": func(k ticket) { l.byVisitor(t, k, "cancel", object{}).Want(204, "") },
		"expired":   func(ticket) { l.Clock.Advance(25 * time.Hour); l.work(t) },
		"no_show":   func(k ticket) { l.approve(t, k.id); l.Clock.Advance(75 * time.Hour); l.work(t) },
	}
	say := object{"reason": "Plans changed"}
	why := object{"comment": "Host is ill"}
	type action struct {
		do func(k ticket) *testkit.Response
		// from lists the states in which it works, and what follows.
		from map[string]string
	}
	open := func(to string) map[string]string {
		return map[string]string{"pending_approval": to, "approved": to}
	}
	staff := func(as testkit.Option, who, what string, body object) func(ticket) *testkit.Response {
		return func(k ticket) *testkit.Response {
			return l.Do(t, http.MethodPost, "/"+who+"/bookings/"+k.id.String()+"/"+what, body, as)
		}
	}
	decide := func(as testkit.Option, who, what string, body object) func(ticket) *testkit.Response {
		return func(k ticket) *testkit.Response { return l.answer(t, as, who, k.id, what, body) }
	}
	move := func(send func(object) func(ticket) *testkit.Response) func(ticket) *testkit.Response {
		return func(k ticket) *testkit.Response { return send(l.at(30 * time.Hour))(k) }
	}
	actions := map[string]action{
		"host approves":     {decide(l.asHost, "employee", "approve", nil), map[string]string{"pending_approval": "approved", "approved": "approved", "no_show": "no_show"}},
		"host declines":     {decide(l.asHost, "employee", "reject", why), map[string]string{"pending_approval": "rejected", "rejected": "rejected"}},
		"override approves": {decide(l.boss, "reception", "approve", why), map[string]string{"pending_approval": "approved"}},
		"override declines": {decide(l.boss, "reception", "reject", why), map[string]string{"pending_approval": "rejected"}},
		"visitor cancels":   {func(k ticket) *testkit.Response { return l.byVisitor(t, k, "cancel", say) }, map[string]string{"pending_approval": "cancelled", "approved": "cancelled", "cancelled": "cancelled"}},
		"host cancels":      {staff(l.asHost, "employee", "cancel", say), map[string]string{"pending_approval": "cancelled", "approved": "cancelled", "cancelled": "cancelled"}},
		"reception cancels": {staff(l.front, "reception", "cancel", say), map[string]string{"pending_approval": "cancelled", "approved": "cancelled", "cancelled": "cancelled"}},
		"visitor moves": {move(func(b object) func(ticket) *testkit.Response {
			return func(k ticket) *testkit.Response { return l.byVisitor(t, k, "reschedule", b) }
		}), open("pending_approval")},
		"host moves":          {move(func(b object) func(ticket) *testkit.Response { return staff(l.asHost, "employee", "reschedule", b) }), open("approved")},
		"reception moves":     {move(func(b object) func(ticket) *testkit.Response { return staff(l.front, "reception", "reschedule", b) }), open("pending_approval")},
		"nobody answers":      {func(ticket) *testkit.Response { l.Clock.Advance(25 * time.Hour); l.work(t); return nil }, map[string]string{"pending_approval": "expired", "approved": "approved", "rejected": "rejected", "cancelled": "cancelled", "expired": "expired", "no_show": "no_show"}},
		"the visit has ended": {func(ticket) *testkit.Response { l.Clock.Advance(80 * time.Hour); l.work(t); return nil }, map[string]string{"pending_approval": "expired", "approved": "no_show", "rejected": "rejected", "cancelled": "cancelled", "expired": "expired", "no_show": "no_show"}},
	}
	// The clock moves for all, so this runs one after another.
	for _, state := range slices.Sorted(maps.Keys(states)) {
		for _, name := range slices.Sorted(maps.Keys(actions)) {
			t.Run(state+", "+name, func(t *testing.T) {
				l.start = l.Clock.Now().Add(72 * time.Hour)
				k := l.arranged(t)
				states[state](k)
				expect(t, "before", l.see(t, k.id).Status, state)
				a := actions[name]
				want, allowed := a.from[state]
				if r := a.do(k); r != nil && allowed {
					r.Want(204, "")
				} else if r != nil && r.Status != 409 {
					t.Errorf("got %d, want a conflict", r.Status)
				}
				expect(t, "after", l.see(t, k.id).Status, cmp.Or(want, state))
				if strings.HasSuffix(name, "cancels") && want == "cancelled" && state != "cancelled" {
					if v := l.follow(t, k); v.Comment == nil || *v.Comment != "Plans changed" {
						t.Errorf("the visitor does not see why: %+v", v)
					}
				}
			})
		}
	}
}

func TestOnlyTheMeetingPersonDecides(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	other := l.colleague(t, "other").SignIn(t)
	k := l.booked(t)
	for name, as := range map[string]testkit.Option{"a colleague": other, "reception": l.front, "an administrator": l.boss} {
		for _, action := range []string{"approve", "reject"} {
			if r := l.answer(t, as, "employee", k.id, action, object{"comment": "x"}); r.Status != 404 && r.Status != 403 {
				t.Errorf("%s could %s: %d", name, action, r.Status)
			}
		}
	}
	l.Do(t, http.MethodGet, "/employee/bookings/"+k.id.String(), nil, other).Want(404, "NOT_FOUND")
	l.Do(t, http.MethodPost, "/employee/bookings/"+k.id.String()+"/cancel", object{"reason": "x"}, other).Want(404, "NOT_FOUND")
	l.Do(t, http.MethodPost, "/employee/bookings/"+k.id.String()+"/reschedule", l.at(5*time.Hour), other).Want(404, "NOT_FOUND")
	expect(t, "of a colleague", l.count(t, "/employee/bookings", other), "0")

	// Answering for somebody needs the permission and a reason, and stays visible.
	l.answer(t, l.front, "reception", k.id, "approve", object{"comment": "x"}).Want(403, "FORBIDDEN")
	l.answer(t, l.asHost, "reception", k.id, "approve", object{"comment": "x"}).Want(403, "FORBIDDEN")
	l.answer(t, l.boss, "reception", k.id, "approve", nil).Want(422, "INVALID_REQUEST")
	l.answer(t, l.boss, "reception", k.id, "approve", object{"comment": "Ravi is travelling"}).Want(204, "")
	if d := l.see(t, k.id).Decision; !d.IsOverride || d.DecidedBy != "boss" {
		t.Errorf("decision %+v", d)
	}
	if _, contents := auditTrail(t, l.Env, k.id); !strings.Contains(contents, "Ravi is travelling") {
		t.Error("the audit log lacks the reason of the override")
	}
	l.answer(t, l.asHost, "employee", k.id, "reject", object{"comment": "x"}).Want(409, "ALREADY_ANSWERED")

	// A reason is required to decline, and the request must be the one that was seen.
	k = l.booked(t)
	l.answer(t, l.asHost, "employee", k.id, "reject", nil).Want(422, "INVALID_REQUEST")
	seen := l.request(t, k.id)
	l.byVisitor(t, k, "reschedule", l.at(40*time.Hour)).Want(204, "")
	l.answer(t, l.asHost, "employee", k.id, "approve", object{"request_id": seen}).Want(409, "BOOKING_CHANGED")
	l.answer(t, l.asHost, "employee", k.id, "approve", object{"request_id": uuid.New()}).Want(409, "BOOKING_CHANGED")
	l.approve(t, k.id)

	// After the deadline it is too late, even if the worker is.
	k = l.booked(t)
	l.Clock.Advance(24 * time.Hour)
	l.answer(t, l.asHost, "employee", k.id, "approve", nil).Want(409, "BOOKING_EXPIRED")
}

func TestOneDecisionInParallel(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.booked(t)
	path := "/employee/bookings/" + k.id.String()
	request := l.request(t, k.id)
	statuses := make([]int, 12)
	var all sync.WaitGroup
	for i := range statuses {
		all.Go(func() {
			action, body := "approve", object{"request_id": request}
			if i%2 == 1 {
				action, body = "reject", body.with(object{"comment": "Not today"})
			}
			statuses[i] = l.Do(t, http.MethodPost, path+"/"+action, body, l.asHost).Status
		})
	}
	all.Wait()
	var decisions, messages int
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT count(*) FROM booking_status_history WHERE booking_id = $1 AND from_status IS NOT NULL`, k.id).Scan(&decisions))
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT count(*) FROM outbox_events WHERE event_type = 'booking.tell_visitor' AND payload->>'about' IN ('approved', 'rejected')`).Scan(&messages))
	slices.Sort(statuses)
	if decisions != 1 || messages != 1 || statuses[0] != 204 || statuses[5] != 204 || statuses[6] != 409 {
		t.Errorf("%d decisions, %d messages, answers %v", decisions, messages, statuses)
	}
}

func TestSubmissionIsChecked(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	hidden, away := l.colleague(t, "hidden"), l.acme.NewUser(t, "away", rbac.RoleEmployee)
	_, err := l.Owner.Exec(context.Background(), `UPDATE employees SET accepts_visitors = false WHERE id = $1`, hidden.EmployeeID)
	testkit.Must(t, err)
	good := l.online(t, "meera@blue.example")
	theirs := l.prove(t, verifyContact(t, l.Env, l.acme, "email", "other@blue.example"))
	who := func(changes object) object { return object{"visitor": good["visitor"].(object).with(changes)} }
	proof := func(changes object) object {
		return who(object{"contact": good["visitor"].(object)["contact"].(object).with(changes)})
	}
	crowd := make([]object, 11)
	for i := range crowd {
		crowd[i] = object{"full_name": "x"}
	}
	now := l.Clock.Now()
	for name, test := range map[string]struct {
		changes object
		status  int
		code    string
	}{
		"unknown location":         {object{"location_id": uuid.New()}, 422, "INVALID_REQUEST"},
		"unknown host":             {object{"meeting_employee_id": uuid.New()}, 422, "INVALID_REQUEST"},
		"host without visitors":    {object{"meeting_employee_id": hidden.EmployeeID}, 422, "INVALID_REQUEST"},
		"host at another location": {object{"meeting_employee_id": away.EmployeeID}, 422, "INVALID_REQUEST"},
		"no purpose":               {object{"purpose": " "}, 422, "INVALID_REQUEST"},
		"in the past":              {object{"scheduled_start": now.Add(-time.Hour)}, 422, "INVALID_REQUEST"},
		"too far ahead":            {object{"scheduled_start": now.Add(91 * 24 * time.Hour), "scheduled_end": now.Add(91*24*time.Hour + time.Hour)}, 422, "INVALID_REQUEST"},
		"ends before it starts":    {object{"scheduled_end": l.start}, 422, "INVALID_REQUEST"},
		"too long":                 {object{"scheduled_end": l.start.Add(8 * 24 * time.Hour)}, 422, "INVALID_REQUEST"},
		"unknown category":         {object{"category_id": uuid.New()}, 422, "INVALID_REQUEST"},
		"no name":                  {who(object{"full_name": ""}), 422, "INVALID_REQUEST"},
		"no contact":               {proof(object{"value": ""}), 422, "CONTACT_NOT_VERIFIED"},
		"another contact":          {proof(object{"value": "somebody@blue.example"}), 422, "CONTACT_NOT_VERIFIED"},
		"unknown kind of contact":  {proof(object{"type": "fax"}), 422, "CONTACT_NOT_VERIFIED"},
		"guessed token":            {proof(object{"verification_token": "x"}), 422, "CONTACT_NOT_VERIFIED"},
		"says verified itself":     {object{"verified": true}, 400, "MALFORMED_REQUEST"},
		"no document":              {object{"document_ids": []uuid.UUID{}}, 422, "INVALID_REQUEST"},
		"document of another":      {object{"document_ids": []uuid.UUID{theirs}}, 422, "INVALID_REQUEST"},
		"unknown document":         {object{"document_ids": []uuid.UUID{uuid.New()}}, 422, "INVALID_REQUEST"},
		"nameless companion":       {object{"companions": []object{{"full_name": ""}}}, 422, "INVALID_REQUEST"},
		"crowd":                    {object{"companions": crowd}, 422, "INVALID_REQUEST"},
	} {
		t.Run(name, func(t *testing.T) { l.submit(t, good.with(test.changes)).Want(test.status, test.code) })
	}
	l.submit(t, good).Want(201, "") // None of these used the verification up.

	// A file that failed its check does not count.
	token := verifyContact(t, l.Env, l.acme, "email", "bad@blue.example")
	var u upload
	l.Do(t, http.MethodPost, "/public/acme/documents/presign", passport(len(infectedPDF)).with(object{"verification_token": token})).Want(201, "").Decode(&u)
	send(t, u, infectedPDF)
	l.Do(t, http.MethodPost, "/public/acme/documents/"+u.ID.String()+"/complete", object{"verification_token": token}).Want(200, "")
	l.work(t)
	infected := good.with(proof(object{"value": "bad@blue.example", "verification_token": token})).with(object{"document_ids": []uuid.UUID{u.ID}})
	l.submit(t, infected).Want(422, "INVALID_REQUEST")

	_, err = l.Owner.Exec(context.Background(), `UPDATE tenant_settings SET public_booking_enabled = false`)
	testkit.Must(t, err)
	l.submit(t, good).Want(403, "BOOKING_DISABLED")
	l.Do(t, http.MethodGet, "/public/acme/categories", nil).Want(403, "BOOKING_DISABLED")
}

func TestCategoriesDecideAboutDocuments(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	var delivery uuid.UUID
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `INSERT INTO visitor_categories (tenant_id, name, requires_document) VALUES ($1, 'Delivery', false) RETURNING id`, l.acme.TenantID).Scan(&delivery))
	expect(t, "categories", l.count(t, "/public/acme/categories", testkit.Bearer("")), "1")
	expect(t, "categories", l.count(t, "/reception/visit-categories", l.front), "1")
	k := l.ticket(t, l.submit(t, l.online(t, "meera@blue.example").with(object{"category_id": delivery, "document_ids": []uuid.UUID{}})))
	expect(t, "identity", l.follow(t, k).Identity.State, "not_required")
	expect(t, "identity", l.see(t, k.id).People[0].Identity, "not_required")
}

func TestRepeatedRequestsMakeOneBooking(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	body, key := l.online(t, "meera@blue.example"), idempotencyKey("abcdefgh1")
	tokens := make([]string, 6)
	var all sync.WaitGroup
	for i := range tokens {
		all.Go(func() {
			var out struct {
				Token string `json:"public_token"`
			}
			l.submit(t, body, key).Want(201, "").Decode(&out)
			tokens[i] = out.Token
		})
	}
	all.Wait()
	if slices.Sort(tokens); tokens[0] != tokens[5] {
		t.Error("the same request made several bookings")
	}
	l.submit(t, body.with(object{"purpose": "Something else"}), key).Want(422, "IDEMPOTENCY_KEY_REUSED")
	l.submit(t, body, idempotencyKey("short")).Want(400, "MALFORMED_REQUEST")
	l.submit(t, body, idempotencyKey("abcdefgh2")).Want(422, "CONTACT_NOT_VERIFIED")

	guest := l.invitation()
	first := l.Do(t, http.MethodPost, "/employee/invitations", guest, l.asHost, key).Want(201, "")
	if again := l.Do(t, http.MethodPost, "/employee/invitations", guest, l.asHost, key).Want(201, ""); string(again.Body) != string(first.Body) {
		t.Error("the invitation was repeated")
	}
	registered := add(t, l.Env, l.front, "/reception/visitors", object{"full_name": "Jo", "mobile": "98765 43210", "location_id": l.acme.LocationID})
	walk := l.walkIn(registered)
	first = l.Do(t, http.MethodPost, "/reception/walk-ins", walk, l.front, key).Want(201, "")
	l.Clock.Advance(time.Minute)
	if again := l.Do(t, http.MethodPost, "/reception/walk-ins", walk, l.front, key).Want(201, ""); string(again.Body) != string(first.Body) {
		t.Error("the walk-in was repeated")
	}
	l.Clock.Advance(25 * time.Hour) // The key is forgotten, and the time of the walk-in has passed.
	l.Do(t, http.MethodPost, "/employee/invitations", guest, l.asHost, key).Want(201, "")
	expect(t, "all", l.count(t, "/employee/bookings", l.asHost), "4")
}

func (l *lobby) invitation() object {
	return object{
		"location_id": l.acme.LocationID, "purpose": "Interview", "scheduled_start": l.start, "scheduled_end": l.start.Add(time.Hour),
		"visitor": object{"full_name": "Jo Paul", "mobile": "98765 43211"},
	}
}

func (l *lobby) walkIn(visitorID uuid.UUID) object {
	return object{
		"location_id": l.acme.LocationID, "purpose": "Delivery", "scheduled_end": l.Clock.Now().Add(2 * time.Hour),
		"visitor_id": visitorID, "meeting_employee_id": l.host.EmployeeID,
	}
}

func TestInvitation(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	_, err := l.Owner.Exec(context.Background(), `UPDATE tenant_settings SET privacy_notice = 'We keep it.', privacy_notice_version = 3`)
	testkit.Must(t, err)
	l.Do(t, http.MethodPost, "/employee/invitations", l.invitation().with(object{"visitor": object{"full_name": "Jo"}}), l.asHost).Want(422, "INVALID_REQUEST")
	l.Do(t, http.MethodPost, "/employee/invitations", l.invitation(), l.front).Want(403, "FORBIDDEN")
	id := add(t, l.Env, l.asHost, "/employee/invitations", l.invitation())
	expect(t, "history", l.history(t, id), "pending_approval approved")
	l.work(t)
	link := l.mail.messages[0]
	expect(t, "messages", l.mail.take(), "+919876543211: You are invited to Tenant acme")
	zone, err := time.LoadLocation("Asia/Kolkata")
	testkit.Must(t, err)
	// Everybody reads the time as clocks show it at the location.
	if when := l.start.In(zone).Format("Monday 2 January 2006, 15:04") + " to "; !strings.Contains(link.Body, when) {
		t.Errorf("the invitation does not say %q: %s", when, link.Body)
	}
	k := ticket{id: id, token: regexp.MustCompile(`https://visit\.example/acme/booking#(\S+)`).FindStringSubmatch(link.Body)[1]}
	if v := l.follow(t, k); v.Status != "approved" || v.Identity.State != "missing" || v.Notice.Version != 3 {
		t.Fatalf("the visitor sees %+v", v)
	}

	// The visitor sends the document with the link, after accepting the notice.
	l.byVisitor(t, k, "documents", passport(len(cleanPDF))).Want(422, "INVALID_REQUEST")
	l.byVisitor(t, k, "documents", passport(len(cleanPDF)).with(object{"privacy_notice_version": 2})).Want(422, "INVALID_REQUEST")
	u := l.sendByLink(t, k, object{"privacy_notice_version": 3})
	if v := l.follow(t, k); v.Identity.State != "waiting" || v.Notice != nil {
		t.Errorf("after the upload the visitor sees %+v", v)
	}
	l.Do(t, http.MethodPost, "/reception/documents/"+u.ID.String()+"/verify", nil, l.front).Want(204, "")
	expect(t, "identity", l.follow(t, k).Identity.State, "verified")
	l.Do(t, http.MethodPost, "/public/bookings/"+l.booked2(t).token+"/documents/"+u.ID.String()+"/complete", nil).Want(404, "NOT_FOUND")
}

// booked2 books with the notice accepted.
func (l *lobby) booked2(t *testing.T) ticket {
	t.Helper()
	body := l.online(t, "someone@blue.example")
	l.submit(t, body).Want(422, "INVALID_REQUEST")
	return l.ticket(t, l.submit(t, body.with(object{"privacy_notice_version": 3})))
}

// sendByLink uploads a document with the link to a booking, and lets the worker check it.
func (l *lobby) sendByLink(t *testing.T, k ticket, changes object) upload {
	t.Helper()
	var u upload
	l.byVisitor(t, k, "documents", passport(len(cleanPDF)).with(changes)).Want(201, "").Decode(&u)
	send(t, u, cleanPDF)
	expect(t, "sent", scanStatus(t, l.Do(t, http.MethodPost, "/public/bookings/"+k.token+"/documents/"+u.ID.String()+"/complete", nil).Want(200, "")), "quarantined")
	l.work(t)
	return u
}

func TestIdentityIsReviewedForEachVisit(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.booked(t)
	l.work(t)
	v := l.see(t, k.id).People[0]
	review := func(id uuid.UUID, action string, body any) *testkit.Response {
		return l.Do(t, http.MethodPost, "/reception/documents/"+id.String()+"/"+action, body, l.front)
	}
	var first uuid.UUID
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT id FROM visitor_documents WHERE visitor_id = $1`, v.VisitorID).Scan(&first))
	expect(t, "queue", l.count(t, "/reception/documents/pending", l.front), "1")
	l.mail.take()
	review(first, "reject", object{"reason": "Too dark"}).Want(204, "")
	if f := l.follow(t, k); f.Identity.State != "rejected" || *f.Identity.Reason != "Too dark" {
		t.Errorf("the visitor sees %+v", f.Identity)
	}
	l.work(t)
	if got := l.mail.take(); !strings.HasSuffix(got, ": Your document for Tenant acme") {
		t.Errorf("messages %q", got)
	}
	second := l.sendByLink(t, k, nil)
	expect(t, "identity", l.see(t, k.id).People[0].Identity, "pending")
	review(second.ID, "verify", nil).Want(204, "")
	expect(t, "identity", l.see(t, k.id).People[0].Identity, "verified")
	review(second.ID, "verify", nil).Want(409, "ALREADY_REVIEWED")
	expect(t, "queue", l.count(t, "/reception/documents/pending", l.front), "0")

	// For the next visit, the same document is looked at again.
	next := add(t, l.Env, l.front, "/reception/walk-ins", l.walkIn(v.VisitorID))
	expect(t, "identity", l.see(t, next).People[0].Identity, "pending")
	expect(t, "queue", l.count(t, "/reception/documents/pending", l.front), "1")
	review(second.ID, "verify", nil).Want(204, "")
	expect(t, "identity", l.see(t, next).People[0].Identity, "verified")
	expect(t, "queue", l.count(t, "/reception/documents/pending", l.front), "0")
	review(second.ID, "reject", object{"reason": "Expired last week"}).Want(204, "")
	expect(t, "identity", l.see(t, next).People[0].Identity, "rejected")
	expect(t, "identity", l.see(t, k.id).People[0].Identity, "rejected")

	for range 7 {
		l.byVisitor(t, k, "documents", passport(9)).Want(201, "")
	}
	for range 3 {
		if r := l.byVisitor(t, k, "documents", passport(9)); r.Status == 429 {
			return
		}
	}
	t.Error("one link can upload without a limit")
}

func TestDocumentsStayUntilTheVisit(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	_, err := l.Owner.Exec(context.Background(), `UPDATE tenant_settings SET document_retention_days = 1, visitor_retention_days = 1`)
	testkit.Must(t, err)
	k := l.booked(t)
	l.approve(t, k.id)
	left := func() (n int) {
		testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT count(*) FROM visitor_documents WHERE deleted_at IS NULL`).Scan(&n))
		return n
	}
	l.Clock.Advance(71 * time.Hour)
	l.work(t)
	expect(t, "before the visit", fmt.Sprint(left()), "1")
	l.Clock.Advance(27 * time.Hour)
	l.work(t)
	expect(t, "after the visit", fmt.Sprint(left()), "0")
	var days float64
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT extract(epoch FROM min(v.retention_until) - min(b.scheduled_end)) / 86400 FROM visitors v, visitor_bookings b`).Scan(&days))
	if days != 1 {
		t.Errorf("the visitor's record goes %v days after the visit", days)
	}
}

// reverified is the same request with a verification that was not used yet.
func (l *lobby) reverified(t *testing.T, body object) object {
	t.Helper()
	_, err := l.Owner.Exec(context.Background(), `UPDATE contact_challenges SET verification_used_at = NULL`)
	testkit.Must(t, err)
	who := body["visitor"].(object)
	return body.with(object{"visitor": who.with(nil), "document_ids": []uuid.UUID{l.prove(t, who["contact"].(object)["verification_token"].(string))}})
}

func TestReturningVisitor(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	body := l.online(t, "office@blue.example")
	first := l.see(t, l.ticket(t, l.submit(t, body)).id).People[0].VisitorID
	// The same address can be verified again only after a while, so tokens are made fresh.
	again := l.reverified(t, body)
	again["visitor"].(object)["full_name"] = "meera nair"
	if id := l.see(t, l.ticket(t, l.submit(t, again)).id).People[0].VisitorID; id != first {
		t.Error("the same person has two records")
	}
	// People share addresses, and names are not proof.
	colleague := l.reverified(t, body)
	colleague["visitor"].(object)["full_name"] = "Jo Paul"
	if id := l.see(t, l.ticket(t, l.submit(t, colleague)).id).People[0].VisitorID; id == first {
		t.Error("a colleague became the same person")
	}
	if id := l.see(t, l.booked(t).id).People[0].VisitorID; id == first {
		t.Error("somebody of the same name became the same person")
	}
}

func TestWalkIn(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	id := add(t, l.Env, l.front, "/reception/visitors", object{"full_name": "Jo", "mobile": "98765 43210", "location_id": l.acme.LocationID})
	start := func(changes object, as testkit.Option) *testkit.Response {
		return l.Do(t, http.MethodPost, "/reception/walk-ins", l.walkIn(id).with(changes), as)
	}
	start(object{"visitor_id": uuid.New()}, l.front).Want(404, "NOT_FOUND")
	start(object{"meeting_employee_id": uuid.New()}, l.front).Want(422, "INVALID_REQUEST")
	start(object{"scheduled_end": l.Clock.Now()}, l.front).Want(422, "INVALID_REQUEST")
	start(nil, l.asHost).Want(403, "FORBIDDEN")
	plant := add(t, l.Env, l.boss, "/admin/locations", object{"name": "Plant", "company_id": l.acme.CompanyID, "timezone": "Asia/Kolkata"})
	start(object{"location_id": plant}, l.front).Want(422, "INVALID_REQUEST")

	walk := l.see(t, add(t, l.Env, l.front, "/reception/walk-ins", l.walkIn(id).with(object{"companions": []object{{"full_name": "Sam"}}})))
	if walk.Source != "walk_in" || walk.Status != "pending_approval" || len(walk.People) != 2 || !walk.Start.Equal(l.Clock.Now()) {
		t.Errorf("walk-in %+v", walk)
	}
	l.work(t)
	expect(t, "messages", l.mail.take(), "ravi: Visit request from Jo")
	l.approve(t, walk.ID)

	later := l.see(t, add(t, l.Env, l.front, "/reception/walk-ins", l.walkIn(id).with(l.at(24*time.Hour))))
	expect(t, "source", later.Source, "reception")
	l.work(t)
	expect(t, "messages", l.mail.take(), "+919876543210: Visit approved at Tenant acme; +919876543210: Visit requested at Tenant acme; ravi: Visit request from Jo")
	expect(t, "of the visitor", l.count(t, "/reception/bookings?visitor_id="+id.String(), l.front), "2")
}

func TestRequestsOfAnInactiveHostGoToOthers(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.booked(t)
	l.work(t)
	l.mail.take()
	if l.see(t, k.id).NeedsFallback {
		t.Error("the host can answer")
	}
	setStatus(t, l.Env, l.boss, l.host.EmployeeID, "inactive").Want(204, "")
	if v := l.see(t, k.id); !v.NeedsFallback || v.Status != "pending_approval" {
		t.Errorf("after the host left: %+v", v)
	}
	expect(t, "queue", l.count(t, "/reception/bookings?needs_fallback=true", l.boss), "1")
	l.work(t)
	expect(t, "messages", l.mail.take(), "boss: Visit request from Meera Nair")
	l.submit(t, l.online(t, "late@blue.example")).Want(422, "INVALID_REQUEST")
	l.answer(t, l.boss, "reception", k.id, "approve", object{"comment": "Ravi has left"}).Want(204, "")
	expect(t, "queue", l.count(t, "/reception/bookings?needs_fallback=true", l.boss), "0")

	// The same after a suspension or the loss of the role. The reminder goes there too.
	mina := l.colleague(t, "mina")
	l.host = mina
	k = l.booked(t)
	l.work(t)
	l.mail.take()
	setRoles(t, l.Env, l.boss, mina.ID).Want(204, "")
	l.work(t)
	expect(t, "messages", l.mail.take(), "boss: Visit request from Meera Nair")
	l.Clock.Advance(12*time.Hour + time.Minute)
	l.work(t)
	expect(t, "messages", l.mail.take(), "boss: Still waiting for an answer: Meera Nair")
	l.Clock.Advance(12 * time.Hour)
	l.work(t)
	expect(t, "nobody answered", l.follow(t, k).Status, "expired")
	if got := l.mail.take(); !strings.HasSuffix(got, ": No answer from Tenant acme") {
		t.Errorf("messages %q", got)
	}
}

func TestMovingAVisit(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.booked(t)
	l.approve(t, k.id)
	l.work(t)
	l.mail.take()
	l.byVisitor(t, k, "reschedule", l.at(-time.Hour)).Want(422, "INVALID_REQUEST")
	l.byVisitor(t, k, "reschedule", l.at(48*time.Hour).with(object{"reason": "Train is late"})).Want(204, "")
	v := l.see(t, k.id)
	if v.Status != "pending_approval" || v.Request.Moved == nil || v.Request.Moved.By != "visitor" || !v.Start.Equal(l.Clock.Now().Add(48*time.Hour)) {
		t.Fatalf("after the visitor moved it: %+v", v)
	}
	l.approve(t, k.id)
	l.work(t)
	l.Do(t, http.MethodPost, "/employee/bookings/"+k.id.String()+"/reschedule", l.at(26*time.Hour), l.asHost).Want(204, "")
	if v = l.see(t, k.id); v.Status != "approved" || v.Request != nil {
		t.Errorf("after the host moved it: %+v", v)
	}
	l.mail.take()
	l.work(t)
	if got := l.mail.take(); !strings.HasSuffix(got, ": New time for your visit to Tenant acme") {
		t.Errorf("messages %q", got)
	}
	// Only the last time counts for the reminder and for the end.
	l.Clock.Advance(2*time.Hour + time.Minute)
	l.work(t)
	if got := l.mail.take(); !strings.HasSuffix(got, ": Your visit to Tenant acme") {
		t.Errorf("messages %q", got)
	}
	l.Clock.Advance(26 * time.Hour)
	l.work(t)
	expect(t, "nobody came", l.follow(t, k).Status, "no_show")
	expect(t, "messages", l.mail.take(), "")
	expect(t, "history", l.history(t, k.id), "pending_approval approved pending_approval approved approved no_show")
}

func TestLinksRevealNothing(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	globex := l.NewTenant(t, "globex")
	k := l.booked(t)
	body := string(l.Do(t, http.MethodGet, "/public/bookings/"+k.token, nil).Want(200, "").Body)
	for _, private := range []string{"Meera", "blue.example", l.host.Email, k.id.String()} {
		if strings.Contains(body, private) {
			t.Errorf("the public view shows %q", private)
		}
	}
	_, rest, _ := strings.Cut(k.token, ".")
	for name, token := range map[string]string{
		"nonsense": "x", "changed": k.token[:len(k.token)-2] + "xx", "another tenant": strings.ReplaceAll(globex.TenantID.String(), "-", "") + "." + rest,
	} {
		for _, action := range []string{"cancel", "reschedule", "documents"} {
			sent := map[string]object{"cancel": {}, "reschedule": l.at(time.Hour), "documents": passport(9)}[action]
			if r := l.byVisitor(t, ticket{token: token}, action, sent); r.Status != 404 {
				t.Errorf("%s with a link that is %s: %d", action, name, r.Status)
			}
		}
		l.Do(t, http.MethodGet, "/public/bookings/"+token, nil).Want(404, "NOT_FOUND")
	}
	var stored string
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT (SELECT string_agg(b::text, '') FROM visitor_bookings b) || (SELECT string_agg(o::text, '') FROM outbox_events o)`).Scan(&stored))
	if strings.Contains(stored, rest) || strings.Contains(stored, "Meera") || strings.Contains(stored, "blue.example") {
		t.Error("the link or the visitor's details are stored readably")
	}
	_, err := l.Owner.Exec(context.Background(), `UPDATE tenants SET status = 'suspended' WHERE id = $1`, l.acme.TenantID)
	testkit.Must(t, err)
	l.Do(t, http.MethodGet, "/public/bookings/"+k.token, nil).Want(404, "NOT_FOUND")
}

func TestBookingsStayWithinReach(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	plant := add(t, l.Env, l.boss, "/admin/locations", object{"name": "Plant", "company_id": l.acme.CompanyID, "timezone": "Asia/Kolkata"})
	gate := l.acme.NewUser(t, "plantdesk", rbac.RoleReception, rbac.Scope{Type: rbac.LocationScope, ID: plant}).SignIn(t)
	globex := l.NewTenant(t, "globex")
	stranger := globex.NewUser(t, "stranger", rbac.RoleTenantAdmin).SignIn(t)
	k := l.booked(t)
	l.work(t)
	visitorID := l.see(t, k.id).People[0].VisitorID
	for name, as := range map[string]testkit.Option{"another desk": gate, "another tenant": stranger} {
		t.Run(name, func(t *testing.T) {
			expect(t, "list", l.count(t, "/reception/bookings", as), "0")
			l.Do(t, http.MethodGet, "/reception/bookings/"+k.id.String(), nil, as).Want(404, "NOT_FOUND")
			l.Do(t, http.MethodPost, "/reception/bookings/"+k.id.String()+"/cancel", object{"reason": "x"}, as).Want(404, "NOT_FOUND")
			l.Do(t, http.MethodPost, "/reception/bookings/"+k.id.String()+"/reschedule", l.at(time.Hour), as).Want(404, "NOT_FOUND")
			l.Do(t, http.MethodGet, "/reception/visitors/"+visitorID.String(), nil, as).Want(404, "NOT_FOUND")
			expect(t, "documents", l.count(t, "/reception/documents/pending", as), "0")
		})
	}
	l.answer(t, stranger, "reception", k.id, "approve", object{"comment": "x"}).Want(404, "NOT_FOUND")

	// A booking at the plant lets its desk work with the visitor, who was registered elsewhere.
	walk := l.walkIn(visitorID).with(object{"location_id": plant})
	add(t, l.Env, l.boss, "/reception/walk-ins", walk)
	if v := getVisitor(t, l.Env, gate, visitorID); v.Email == nil || strings.Contains(v.Email.Value, "*") {
		t.Errorf("the plant's desk sees %+v", v.Email)
	}
	expect(t, "documents", l.count(t, "/reception/documents/pending", gate), "1")
	expect(t, "list", l.count(t, "/reception/bookings", gate), "1")
}

func TestBookingSearch(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.booked(t)
	add(t, l.Env, l.asHost, "/employee/invitations", l.invitation().with(l.at(10*time.Hour)))
	day := func(from, to time.Duration) string {
		return "from=" + l.Clock.Now().Add(from).Format(time.RFC3339) + "&to=" + l.Clock.Now().Add(to).Format(time.RFC3339)
	}
	for query, want := range map[string]string{
		"": "2", "search=meera": "1", "search=blue": "1", "search=RAVI": "2", "search=nobody": "0", "status=approved": "1", "status=expired": "0",
		day(0, 24*time.Hour): "1", day(24*time.Hour, 100*time.Hour): "1", day(0, time.Hour): "0",
		"location_id=" + l.acme.LocationID.String(): "2", "location_id=" + uuid.NewString(): "0", "order=newest": "2",
	} {
		expect(t, query, l.count(t, "/reception/bookings?"+query, l.front), want)
	}
	for _, query := range []string{"status=x", "from=x", "location_id=x", "cursor=x"} {
		if r := l.Do(t, http.MethodGet, "/reception/bookings?"+query, nil, l.front); r.Status != 422 && r.Status != 400 {
			t.Errorf("%s: %d", query, r.Status)
		}
	}
	_, err := l.Owner.Exec(context.Background(), `INSERT INTO visitor_bookings (tenant_id, visitor_id, employee_id, location_id, source, purpose, scheduled_start, scheduled_end, status, public_token_hash, submitted_at)
		SELECT tenant_id, visitor_id, employee_id, location_id, source, 'Many', scheduled_start, scheduled_end, 'cancelled', sha256(n::text::bytea), submitted_at FROM visitor_bookings, generate_series(1, 60) n WHERE id = $1`, k.id)
	testkit.Must(t, err)
	_, err = l.Owner.Exec(context.Background(), `INSERT INTO booking_visitors (tenant_id, booking_id, visitor_id, is_primary) SELECT tenant_id, id, visitor_id, true FROM visitor_bookings WHERE purpose = 'Many'`)
	testkit.Must(t, err)
	for _, order := range []string{"soonest", "newest"} {
		seen, cursor := map[uuid.UUID]bool{}, ""
		for {
			var page struct {
				Items      []bookingView
				NextCursor *string `json:"next_cursor"`
			}
			l.Do(t, http.MethodGet, "/reception/bookings?order="+order+"&cursor="+cursor, nil, l.front).Want(200, "").Decode(&page)
			for _, item := range page.Items {
				seen[item.ID] = true
			}
			if page.NextCursor == nil {
				break
			}
			cursor = *page.NextCursor
		}
		if len(seen) != 62 {
			t.Errorf("%s: %d bookings on all pages", order, len(seen))
		}
	}
}

func TestBookingPolicy(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	put := func(notice any, hours int, as testkit.Option) *testkit.Response {
		return l.Do(t, http.MethodPut, "/admin/booking-policy", object{"booking_enabled": true, "approval_expiry_hours": hours, "privacy_notice": notice}, as)
	}
	put("x", 1, l.front).Want(403, "FORBIDDEN")
	put("x", 0, l.boss).Want(422, "INVALID_REQUEST")
	put(strings.Repeat("x", 5001), 1, l.boss).Want(422, "INVALID_REQUEST")
	version := func() (v int) {
		testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT privacy_notice_version FROM tenant_settings WHERE tenant_id = $1`, l.acme.TenantID).Scan(&v))
		return v
	}
	before := version()
	put(" We keep it.\r\nBriefly. ", 2, l.boss).Want(204, "")
	put("We keep it.\nBriefly.", 3, l.boss).Want(204, "")
	if version() != before+1 {
		t.Errorf("version %d after %d", version(), before)
	}
	body := l.online(t, "meera@blue.example")
	l.submit(t, body).Want(422, "INVALID_REQUEST")
	l.submit(t, body.with(object{"privacy_notice_version": before})).Want(422, "INVALID_REQUEST")
	k := l.ticket(t, l.submit(t, body.with(object{"privacy_notice_version": before + 1})))
	var accepted int
	testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT notice_version FROM consent_records WHERE booking_id = $1`, k.id).Scan(&accepted))
	if accepted != before+1 {
		t.Errorf("accepted version %d", accepted)
	}
	var policy json.RawMessage
	l.Do(t, http.MethodGet, "/admin/booking-policy", nil, l.boss).Want(200, "").Decode(&policy)
	expect(t, "policy", string(policy), `{"booking_enabled":true,"approval_expiry_hours":3,"privacy_notice":"We keep it.\nBriefly."}`)
	l.Clock.Advance(3*time.Hour + time.Minute)
	l.work(t)
	expect(t, "after the deadline", l.follow(t, k).Status, "expired")
}

func TestOwnBookingsNeedAnEmployeeRole(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	auditor := l.acme.NewUser(t, "auditor", rbac.RoleAuditor).SignIn(t)
	id := uuid.NewString()
	answer := object{"request_id": id, "comment": "x"}
	for _, request := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/employee/bookings", nil},
		{http.MethodGet, "/employee/bookings/pending", nil},
		{http.MethodGet, "/employee/bookings/" + id, nil},
		{http.MethodGet, "/employee/visitors/upcoming", nil},
		{http.MethodPost, "/employee/bookings/" + id + "/approve", answer},
		{http.MethodPost, "/employee/bookings/" + id + "/reject", answer},
		{http.MethodPost, "/employee/bookings/" + id + "/cancel", object{"reason": "x"}},
		{http.MethodPost, "/employee/bookings/" + id + "/reschedule", l.at(time.Hour)},
		{http.MethodPost, "/employee/invitations", l.invitation()},
		{http.MethodPost, "/reception/walk-ins", l.walkIn(uuid.New())},
	} {
		l.Do(t, request.method, request.path, request.body).Want(401, "UNAUTHENTICATED")
		l.Do(t, request.method, request.path, request.body, auditor).Want(403, "FORBIDDEN")
	}
}

func TestPublicBookingsAreRateLimited(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	for range 30 {
		l.submit(t, object{}).Want(422, "CONTACT_NOT_VERIFIED")
	}
	l.submit(t, object{}).Want(429, "RATE_LIMITED")
	k := ticket{token: "x"}
	for range 60 {
		l.byVisitor(t, k, "cancel", object{}).Want(404, "NOT_FOUND")
	}
	l.byVisitor(t, k, "cancel", object{}).Want(429, "RATE_LIMITED")
}
