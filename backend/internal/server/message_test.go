package server_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/notification"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

type messageLog struct {
	Items []struct {
		ID       uuid.UUID `json:"id"`
		Type     string    `json:"type"`
		About    string    `json:"about"`
		State    string    `json:"state"`
		Channels []string  `json:"channels"`
		Attempts int       `json:"attempts"`
		Problem  *string   `json:"problem"`
		CanRetry bool      `json:"can_retry"`
	} `json:"items"`
}

func (l *lobby) messages(t *testing.T, state string) (log messageLog) {
	t.Helper()
	l.Do(t, http.MethodGet, "/admin/messages?state="+state, nil, l.boss).Want(200, "").Decode(&log)
	return log
}

func (m messageLog) String() string {
	all := []string{}
	for _, item := range m.Items {
		all = append(all, strings.TrimSpace(item.Type+" "+item.About))
	}
	slices.Sort(all)
	return strings.Join(all, ", ")
}

func titles(n notices) string {
	all := make([]string, len(n.Items))
	for i, item := range n.Items {
		all[i] = item.Title
	}
	return strings.Join(all, "; ")
}

func TestSomebodyIsToldWhoHasNotLeft(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.work(t)
	c.through(t, "entry", token).Want(200, "")
	c.work(t)
	c.mail.take()
	before := titles(c.notices(t, c.asHost))

	// The visit takes an hour, and an hour more is allowed.
	c.Clock.Advance(time.Hour + 50*time.Minute)
	c.work(t)
	expect(t, "within the time", c.mail.take(), "")
	if l := c.inside(t, c.guard); l.Items[0].Overdue {
		t.Error("the visitor counts as late too early")
	}

	// More time counts for those who are inside already.
	c.Do(t, http.MethodPut, "/admin/pass-policy", object{"early_entry_minutes": 30, "grace_minutes": 30, "late_minutes": 90}, c.boss).Want(204, "")
	c.Clock.Advance(20 * time.Minute)
	c.work(t)
	expect(t, "after more time was allowed", c.mail.take(), "")
	c.Clock.Advance(20 * time.Minute)
	c.work(t)
	expect(t, "email", c.mail.take(), "ravi: Meera Nair has not left yet")
	expect(t, "host", titles(c.notices(t, c.asHost)), "Meera Nair has not left yet; "+before)
	expect(t, "supervisor", titles(c.notices(t, c.lead)), "Meera Nair has not left yet")
	expect(t, "guard", titles(c.notices(t, c.guard)), "")
	if l := c.inside(t, c.guard); !l.Items[0].Overdue {
		t.Error("the visitor does not count as late")
	}

	c.Clock.Advance(10 * time.Hour)
	c.work(t)
	expect(t, "told once", titles(c.notices(t, c.lead)), "Meera Nair has not left yet")
}

func TestNobodyHearsOfAVisitorWhoLeftInTime(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	c.through(t, "exit", token).Want(200, "")
	c.work(t)
	c.mail.take()
	c.Clock.Advance(5 * time.Hour)
	c.work(t)
	expect(t, "email", c.mail.take(), "")
	expect(t, "supervisor", titles(c.notices(t, c.lead)), "")
}

func (l *lobby) alert(t *testing.T, as testkit.Option, location uuid.UUID, kind, message, key string) *testkit.Response {
	t.Helper()
	l.Clock.Advance(time.Millisecond) // So that the order is certain.
	return l.Do(t, http.MethodPost, "/gate/emergency-alerts", object{"location_id": location, "kind": kind, "message": message}, as, idempotencyKey(key))
}

func TestEmergencyAlertReachesEverybodyThere(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	mina := c.Lasting(t, c.colleague(t, "mina").SignIn(t))
	elsewhere := c.Lasting(t, c.acme.NewUser(t, "omar", rbac.RoleEmployee).SignIn(t)) // Works at no location.
	stranger := c.NewTenant(t, "other")
	theirs := c.Lasting(t, stranger.NewUser(t, "zoe", rbac.RoleTenantAdmin).SignIn(t))
	c.phone(t, mina, phoneA)
	_, token := c.expected(t)
	c.through(t, "entry", token).Want(200, "")
	c.notices(t, mina) // Keeps the session alive on the new day.
	c.work(t)
	c.mail.take()
	c.phones.take()

	var sent struct {
		ID       uuid.UUID `json:"id"`
		Staff    int       `json:"staff"`
		Visitors int       `json:"visitors"`
	}
	const text = "Leave by the east stairs. Meet in the car park."
	c.alert(t, c.lead, c.acme.LocationID, "emergency", text, "first-alert").Want(201, "").Decode(&sent)
	if sent.Staff < 5 || sent.Visitors != 1 {
		t.Errorf("for %+v", sent)
	}
	c.work(t)
	mail := c.mail.take()
	for _, who := range []string{"ravi", "mina", "+919876543210", "guard", "front", "boss", "lead"} {
		if n := strings.Count(mail, who+": Emergency at "); n != 1 {
			t.Errorf("%s got %d messages: %s", who, n, mail)
		}
	}
	if strings.Contains(mail, "omar") || strings.Contains(mail, "zoe") {
		t.Errorf("somebody elsewhere was told: %s", mail)
	}
	n := c.notices(t, mina)
	if len(n.Items) != 1 || n.Items[0].Type != "emergency" || n.Items[0].BookingID != uuid.Nil {
		t.Errorf("inbox: %+v", n)
	}
	// Unlike other alerts, this one says on the locked phone what to do.
	if len(c.phones.sent) != 1 || c.phones.sent[0].Body != text || !strings.HasPrefix(c.phones.sent[0].Title, "Emergency at ") {
		t.Errorf("phone: %+v", c.phones.sent)
	}

	// Pressed twice, or sent again because the answer got lost.
	var again struct {
		ID uuid.UUID `json:"id"`
	}
	c.alert(t, c.lead, c.acme.LocationID, "emergency", text, "first-alert").Want(201, "").Decode(&again)
	if again.ID != sent.ID {
		t.Error("a repeated request made a second alert")
	}
	c.alert(t, c.lead, c.acme.LocationID, "all_clear", "Come back.", "first-alert").Want(422, "IDEMPOTENCY_KEY_REUSED")
	c.work(t)
	expect(t, "nothing twice", c.mail.take(), "")
	c.alert(t, c.lead, c.acme.LocationID, "all_clear", "Come back.", "second-alert").Want(201, "")
	c.work(t)
	if mail := c.mail.take(); !strings.Contains(mail, "ravi: All clear at ") {
		t.Errorf("all clear: %s", mail)
	}

	// Who may do what.
	c.alert(t, c.guard, c.acme.LocationID, "emergency", "x", uuid.NewString()).Want(403, "FORBIDDEN")
	c.alert(t, elsewhere, c.acme.LocationID, "emergency", "x", uuid.NewString()).Want(403, "FORBIDDEN")
	c.alert(t, c.lead, stranger.LocationID, "emergency", "x", uuid.NewString()).Want(404, "NOT_FOUND")
	c.alert(t, theirs, c.acme.LocationID, "emergency", "x", uuid.NewString()).Want(404, "NOT_FOUND")
	c.alert(t, c.boss, c.acme.LocationID, "drill", "x", uuid.NewString()).Want(422, "INVALID_REQUEST")
	c.alert(t, c.boss, c.acme.LocationID, "emergency", " ", uuid.NewString()).Want(422, "INVALID_REQUEST")
	type list struct {
		Items []struct {
			Kind string `json:"kind"`
			By   string `json:"sent_by"`
		} `json:"items"`
	}
	var seen, foreign list
	c.Do(t, http.MethodGet, "/gate/emergency-alerts", nil, c.guard).Want(200, "").Decode(&seen)
	if len(seen.Items) != 2 || seen.Items[0].Kind != "all_clear" || seen.Items[1].Kind != "emergency" {
		t.Errorf("list: %+v", seen)
	}
	c.Do(t, http.MethodGet, "/gate/emergency-alerts", nil, theirs).Want(200, "").Decode(&foreign)
	if len(foreign.Items) != 0 {
		t.Error("another organization sees the alerts")
	}
	if actions, _ := auditTrail(t, c.Env, c.acme.LocationID); strings.Count(actions, "emergency.alert_sent") != 2 {
		t.Errorf("audit: %s", actions)
	}
}

// An alarm that could not be sent for an hour is not sent at all.
func TestAlertsGoStale(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	c.work(t)
	c.mail.take()
	c.alert(t, c.boss, c.acme.LocationID, "emergency", "Leave.", uuid.NewString()).Want(201, "")
	c.Clock.Advance(61 * time.Minute)
	c.work(t)
	expect(t, "mail", c.mail.take(), "")
}

func (l *lobby) word(t *testing.T, key, channel string, body object) *testkit.Response {
	t.Helper()
	return l.Do(t, http.MethodPut, "/admin/message-wordings/"+key+"/"+channel, body, l.boss)
}

func TestOrganizationsWriteTheirOwnMessages(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	k := l.booked(t)
	l.work(t)
	l.mail.take()
	l.word(t, "visitor.approved", "email", object{"subject": "See you at {location}", "text": "{host} expects you, {visitor}. Bring a hard hat."}).Want(204, "")
	l.word(t, "visitor.approved", "sms", object{"subject": "", "text": "{host} expects you."}).Want(204, "")
	l.answer(t, l.asHost, "employee", k.id, "approve", object{"comment": "Use {host} at the door"}).Want(204, "")
	l.work(t)
	if len(l.mail.messages) != 1 {
		t.Fatalf("%d messages", len(l.mail.messages))
	}
	m := l.mail.messages[0]
	for _, part := range []string{" expects you, Meera Nair. Bring a hard hat.\n\nUse {host} at the door\n\n", "https://visit.example/acme/booking#"} {
		if !strings.Contains(m.Body, part) {
			t.Errorf("%q is missing in %q", part, m.Body)
		}
	}
	if !strings.HasPrefix(m.Subject, "See you at ") || strings.Contains(m.Subject, "{") {
		t.Errorf("subject %q", m.Subject)
	}
	l.mail.take()

	// What GatePass cannot fill in is not accepted.
	for name, body := range map[string]object{
		"text":    {"subject": "x", "text": "Hello {name}"},
		"subject": {"subject": "Hello {person}", "text": "x"},
	} {
		r := l.word(t, "visitor.approved", "email", body).Want(422, "INVALID_REQUEST")
		if !strings.Contains(string(r.Body), `"`+name+`"`) {
			t.Errorf("%s: %s", name, r.Body)
		}
	}
	l.word(t, "visitor.approved", "email", object{"subject": "", "text": "x"}).Want(422, "INVALID_REQUEST")
	l.word(t, "visitor.approved", "email", object{"subject": "x", "text": "an open {brace"}).Want(422, "INVALID_REQUEST")
	l.word(t, "visitor.approved", "sms", object{"subject": "", "text": strings.Repeat("x", 301)}).Want(422, "INVALID_REQUEST")
	l.word(t, "visitor.unknown", "email", object{"subject": "x", "text": "x"}).Want(404, "NOT_FOUND")
	l.word(t, "host.arrived", "email", object{"subject": "{person} is here", "text": "Pick up {person}."}).Want(204, "")

	// Another organization keeps the usual text.
	other := l.NewTenant(t, "other")
	theirs := other.NewUser(t, "zoe", rbac.RoleTenantAdmin).SignIn(t)
	type wordings struct {
		Items []struct {
			Key   string             `json:"key"`
			Email *notification.Text `json:"email"`
			SMS   *notification.Text `json:"sms"`
		} `json:"items"`
	}
	own := func(as testkit.Option) string {
		t.Helper()
		var w wordings
		l.Do(t, http.MethodGet, "/admin/message-wordings", nil, as).Want(200, "").Decode(&w)
		all := []string{}
		for _, item := range w.Items {
			if item.Email != nil {
				all = append(all, item.Key+" email")
			}
			if item.SMS != nil {
				all = append(all, item.Key+" sms")
			}
		}
		if len(w.Items) != len(notification.Wordings) {
			t.Errorf("%d messages", len(w.Items))
		}
		return strings.Join(all, ", ")
	}
	expect(t, "own", own(l.boss), "visitor.approved email, visitor.approved sms, host.arrived email")
	expect(t, "of others", own(theirs), "")

	l.Do(t, http.MethodDelete, "/admin/message-wordings/visitor.approved/email", nil, l.boss).Want(204, "")
	expect(t, "after a reset", own(l.boss), "visitor.approved sms, host.arrived email")
	k = l.arranged(t) // Their contact is a mobile number.
	l.approve(t, k.id)
	l.work(t)
	if !slices.ContainsFunc(l.mail.messages, func(m notification.Message) bool { return strings.HasPrefix(m.Body, "ravi expects you.\n") }) {
		t.Errorf("text messages: %+v", l.mail.messages)
	}
	l.mail.take()
	l.Do(t, http.MethodDelete, "/admin/message-wordings/visitor.approved/sms", nil, l.boss).Want(204, "")
	k = l.arranged(t)
	l.approve(t, k.id)
	l.work(t)
	if mail := l.mail.take(); !strings.Contains(mail, "Visit approved at ") {
		t.Errorf("after a reset: %s", mail)
	}
}

// Every usual text can be filled in completely.
func TestUsualMessagesUseKnownPlaceholders(t *testing.T) {
	t.Parallel()
	for _, w := range notification.Wordings {
		if unknown := w.UnknownPlaceholder(w.Default.Subject + w.Default.Text); unknown != "" {
			t.Errorf("%s uses %s", w.Key, unknown)
		}
	}
}

// A mail server that is out of order changes nothing about who came in, and the messages
// follow once it works again.
func TestAFailedMessageUndoesNothing(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	k, token := c.expected(t)
	c.work(t)
	c.mail.take()
	c.mail.down = errors.New("connection refused by mail.internal")
	c.through(t, "entry", token).Want(200, "")
	c.tryWork(t, c.service())
	if n := c.scalar(t, `SELECT count(*) FROM visit_sessions WHERE status = 'inside'`); n != 1 {
		t.Errorf("%d visitors inside", n)
	}
	log := c.messages(t, "retrying")
	expect(t, "retrying", log.String(), "booking.tell_host arrived")
	if item := log.Items[0]; item.Problem == nil || *item.Problem != "failed" || item.CanRetry || item.Attempts != 1 || !slices.Equal(item.Channels, []string{"email"}) {
		t.Errorf("%+v", item)
	}

	c.mail.down = nil
	c.Clock.Advance(time.Minute)
	c.tryWork(t, c.service())
	expect(t, "later", c.mail.take(), "ravi: Meera Nair has arrived")
	expect(t, "nothing left", c.messages(t, "retrying").String(), "")

	// The log has neither names nor addresses nor what a server answered.
	r := c.Do(t, http.MethodGet, "/admin/messages", nil, c.boss).Want(200, "")
	for _, private := range []string{"Meera", "@", "mail.internal", k.token} {
		if strings.Contains(string(r.Body), private) {
			t.Errorf("the log has %q", private)
		}
	}
}

func TestFailedMessagesCanBeSentAgain(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.work(t)
	c.mail.take()
	c.mail.down = outbox.Permanent(errors.New("recipient refused"))
	c.through(t, "entry", token).Want(200, "")
	c.Do(t, http.MethodPost, "/auth/password/forgot", object{"tenant": "acme", "identifier": "guard@acme.example"})
	c.tryWork(t, c.service())
	log := c.messages(t, "failed")
	if len(log.Items) == 0 {
		t.Fatal("nothing has failed")
	}
	retry := func(as testkit.Option, id uuid.UUID) *testkit.Response {
		t.Helper()
		return c.Do(t, http.MethodPost, "/admin/messages/"+id.String()+"/retry", nil, as)
	}
	var arrived uuid.UUID
	for _, item := range log.Items {
		if item.Type == "booking.tell_host" {
			arrived = item.ID
			if !item.CanRetry || *item.Problem != "refused" {
				t.Errorf("%+v", item)
			}
		} else if item.CanRetry {
			t.Errorf("a secret can be sent again: %+v", item)
		} else {
			retry(c.boss, item.ID).Want(409, "MESSAGE_TOO_LATE")
		}
	}
	retry(c.lead, arrived).Want(403, "FORBIDDEN")
	stranger := c.NewTenant(t, "other").NewUser(t, "zoe", rbac.RoleTenantAdmin).SignIn(t)
	retry(stranger, arrived).Want(404, "NOT_FOUND")

	c.mail.down = nil
	retry(c.boss, arrived).Want(204, "")
	retry(c.boss, arrived).Want(409, "MESSAGE_NOT_FAILED")
	c.tryWork(t, c.service())
	if mail := c.mail.take(); !strings.Contains(mail, "ravi: Meera Nair has arrived") {
		t.Errorf("sent %q", mail)
	}
	retry(c.boss, arrived).Want(409, "MESSAGE_NOT_FAILED")
	if actions, _ := auditTrail(t, c.Env, arrived); actions != "message.retried" {
		t.Errorf("audit: %s", actions)
	}

	// An hour later nobody needs to hear of an arrival.
	c.mail.down = outbox.Permanent(errors.New("recipient refused"))
	c.through(t, "exit", token).Want(200, "")
	c.alert(t, c.boss, c.acme.LocationID, "emergency", "Leave.", uuid.NewString()).Want(201, "")
	c.tryWork(t, c.service())
	old := c.messages(t, "failed").Items[0]
	c.Clock.Advance(2 * time.Hour)
	c.Do(t, http.MethodPost, "/admin/messages/"+old.ID.String()+"/retry", nil, c.boss).Want(409, "MESSAGE_TOO_LATE")
}

// A worker can die after the provider took a message and before the outbox knows it.
func TestAMessageThatWentOutIsNotSentAgain(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.phone(t, c.asHost, phoneA)
	c.work(t)
	c.mail.take()
	c.through(t, "entry", token).Want(200, "")
	c.alert(t, c.boss, c.acme.LocationID, "emergency", "Leave.", uuid.NewString()).Want(201, "")
	c.work(t)
	if c.mail.take() == "" || len(c.phones.sent) == 0 {
		t.Fatal("nothing went out")
	}
	c.phones.take()
	_, err := c.Owner.Exec(context.Background(), `UPDATE outbox_events SET status = 'pending', finished_at = NULL WHERE event_type IN ('booking.tell_host', 'emergency.tell', 'emergency.push', 'notification.push')`)
	testkit.Must(t, err)
	before := titles(c.notices(t, c.asHost))
	c.work(t)
	expect(t, "mail", c.mail.take(), "")
	pushed, _ := c.phones.take()
	expect(t, "phones", pushed, "")
	expect(t, "inbox", titles(c.notices(t, c.asHost)), before)
}

// Several workers share the work, and each message goes out once.
func TestWorkersShareMessages(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	const people = 30
	for i := range people {
		l.colleague(t, fmt.Sprintf("colleague%d", i))
	}
	l.work(t)
	l.mail.take()
	l.alert(t, l.boss, l.acme.LocationID, "emergency", "Leave.", uuid.NewString()).Want(201, "")
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() { l.tryWork(t, l.service()) })
	}
	all.Wait()
	mail := strings.Split(l.mail.take(), "; ")
	colleagues := slices.DeleteFunc(slices.Clone(mail), func(m string) bool { return !strings.HasPrefix(m, "colleague") })
	if len(colleagues) != people || len(slices.Compact(slices.Clone(mail))) != len(mail) {
		t.Errorf("%d messages for %d colleagues: %v", len(colleagues), people, mail)
	}
}

// With an adapter for WhatsApp, messages about visits go there. Codes stay with SMS.
func TestVisitsCanGoThroughWhatsApp(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	service, whatsapp, mail := c.service(), &letterbox{}, &letterbox{}
	service.WhatsApp, service.Email = whatsapp, mail
	_, err := c.Owner.Exec(context.Background(), `UPDATE employees SET work_mobile = '+919812345678', work_email = NULL WHERE id = $1`, c.host.EmployeeID)
	testkit.Must(t, err)
	c.arranged(t)
	c.mail.take()
	c.tryWork(t, service)
	if got := whatsapp.take(); !strings.Contains(got, "+919812345678: Visit request from Meera Nair") {
		t.Errorf("WhatsApp got %q", got)
	}
	expect(t, "SMS", c.mail.take(), "")
	testkit.Must(t, c.App.InTenant(context.Background(), c.acme.TenantID, func(q *db.Queries) error {
		sent, err := q.ListMessages(context.Background(), db.ListMessagesParams{TenantID: c.acme.TenantID, EventTypes: notification.MessageTypes(), State: "sent", PageSize: 50})
		if err == nil && !slices.ContainsFunc(sent, func(m db.ListMessagesRow) bool { return slices.Equal(m.Channels, []string{"whatsapp"}) }) {
			t.Error("the log does not say WhatsApp")
		}
		return err
	}))
}
