package server_test

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/notification"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

// fakePhones stands in for the push provider.
type fakePhones struct {
	mu     sync.Mutex
	sent   []notification.Push
	tokens []string
	dead   []string
}

func (f *fakePhones) Provider() string { return "test" }

func (f *fakePhones) Push(_ context.Context, tokens []string, p notification.Push) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent, f.tokens = append(f.sent, p), append(f.tokens, tokens...)
	return f.dead, nil
}

// take returns what phones showed since the last call, and which phones.
func (f *fakePhones) take() (titles, tokens string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	all := make([]string, len(f.sent))
	for i, p := range f.sent {
		all[i] = p.Title
	}
	slices.Sort(all)
	titles, tokens = strings.Join(all, "; "), strings.Join(f.tokens, "; ")
	f.sent, f.tokens = nil, nil
	return titles, tokens
}

type notices struct {
	Items []struct {
		ID        uuid.UUID  `json:"id"`
		Type      string     `json:"type"`
		Title     string     `json:"title"`
		BookingID uuid.UUID  `json:"booking_id"`
		ReadAt    *time.Time `json:"read_at"`
		CreatedAt time.Time  `json:"created_at"`
	} `json:"items"`
	Unread int `json:"unread"`
}

func (l *lobby) notices(t *testing.T, as testkit.Option) (n notices) {
	t.Helper()
	l.Do(t, http.MethodGet, "/employee/notifications", nil, as).Want(200, "").Decode(&n)
	return n
}

func (l *lobby) phone(t *testing.T, as testkit.Option, token string) {
	t.Helper()
	l.Do(t, http.MethodPut, "/auth/push-token", object{"token": token, "platform": "android"}, as).Want(204, "")
}

const phoneA, phoneB = "ExponentPushToken[aaaaaaaaaaaaaaaaaaaaaa]", "ExponentPushToken[bbbbbbbbbbbbbbbbbbbbbb]"

// The host hears of the request, the arrival and the departure. The phone shows no name.
func TestHostIsToldAboutTheVisit(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	c.phone(t, c.asHost, phoneA)
	c.arranged(t)
	c.work(t)
	c.mail.take()
	if titles, tokens := c.phones.take(); titles != "Somebody would like to visit you" || tokens != phoneA {
		t.Errorf("request: %q on %s", titles, tokens)
	}
	k, token := c.expected(t)
	c.work(t)
	c.phones.take()
	c.mail.take()
	c.notices(t, c.asHost) // Keeps the session alive on the new day.
	c.through(t, "entry", token).Want(200, "")
	c.work(t)
	expect(t, "no email beside the phone", c.mail.take(), "")
	if len(c.phones.sent) != 1 {
		t.Fatalf("%d messages about the arrival", len(c.phones.sent))
	}
	p := c.phones.sent[0]
	if want := map[string]string{"type": "arrived", "booking_id": k.id.String()}; !maps.Equal(p.Data, want) || strings.Contains(p.Title+p.Body, "Meera") {
		t.Errorf("the phone gets %+v", p)
	}
	c.phones.take()
	c.through(t, "exit", token).Want(200, "")
	c.work(t)
	titles, _ := c.phones.take()
	expect(t, "leaving", titles, "Your visitor has left")

	n := c.notices(t, c.asHost)
	got := []string{}
	for _, item := range n.Items {
		got = append(got, item.Title)
		if item.ReadAt != nil || item.BookingID != k.id && item.Type != "request" {
			t.Errorf("%+v", item)
		}
	}
	expect(t, "inbox", strings.Join(got, "; "), "Meera Nair has left; Meera Nair has arrived; Visit request from Meera Nair")
	expect(t, "unread", strconv.Itoa(n.Unread), "3")

	// What came in after the list was shown stays unread.
	c.Do(t, http.MethodPost, "/employee/notifications/read", object{"until": n.Items[1].CreatedAt}, c.asHost).Want(204, "")
	expect(t, "unread", strconv.Itoa(c.notices(t, c.asHost).Unread), "1")

	// Nobody else reads or changes them.
	mina := c.Lasting(t, c.colleague(t, "mina").SignIn(t))
	if other := c.notices(t, mina); len(other.Items) != 0 || other.Unread != 0 {
		t.Errorf("a colleague sees %+v", other)
	}
	c.Do(t, http.MethodPost, "/employee/notifications/read", object{"until": c.Clock.Now().Add(time.Hour)}, mina).Want(204, "")
	expect(t, "unread", strconv.Itoa(c.notices(t, c.asHost).Unread), "1")
}

func TestHostWithoutAPhoneGetsAnEmail(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.work(t)
	c.mail.take()
	c.through(t, "entry", token).Want(200, "")
	c.work(t)
	expect(t, "arrival", c.mail.take(), "ravi: Meera Nair has arrived")
	c.through(t, "exit", token).Want(200, "")
	c.work(t)
	expect(t, "departure", c.mail.take(), "")
	if titles, _ := c.phones.take(); titles != "" {
		t.Errorf("a push without a phone: %s", titles)
	}
}

func TestPushTokensFollowTheSession(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	l.phones.take()
	request := func() string {
		t.Helper()
		l.booked(t)
		l.work(t)
		_, tokens := l.phones.take()
		return tokens
	}
	tokens := func() string {
		t.Helper()
		var all string
		testkit.Must(t, l.Owner.QueryRow(context.Background(), `SELECT coalesce(string_agg(token, '; ' ORDER BY token), '') FROM push_tokens`).Scan(&all))
		return all
	}

	// Two phones, and a token that changes.
	second := l.Lasting(t, l.host.SignIn(t))
	l.phone(t, l.asHost, "ExpoPushToken[old-token-of-the-phone]")
	l.phone(t, l.asHost, phoneA)
	l.phone(t, second, phoneB)
	expect(t, "both phones", request(), phoneA+"; "+phoneB)

	// Signing out ends the messages at once.
	l.Do(t, http.MethodPost, "/auth/logout", nil, second).Want(204, "")
	expect(t, "after sign-out", request(), phoneA)
	l.Do(t, http.MethodDelete, "/auth/push-token", nil, l.asHost).Want(204, "")
	expect(t, "switched off", request(), "")

	// The phone changes hands, even to another organization.
	l.phone(t, l.asHost, phoneA)
	other := l.NewTenant(t, "other").NewUser(t, "zoe", "employee")
	l.phone(t, other.SignIn(t), phoneA)
	expect(t, "the phone of somebody else", request(), "")

	// A token that the provider no longer knows is dropped.
	l.phone(t, l.asHost, phoneB)
	l.phones.dead = []string{phoneB}
	expect(t, "last message", request(), phoneB)
	expect(t, "tokens", tokens(), phoneA)

	for name, body := range map[string]object{
		"token":    {"token": "https://example.com", "platform": "ios"},
		"platform": {"token": phoneA, "platform": "web"},
	} {
		r := l.Do(t, http.MethodPut, "/auth/push-token", body, l.asHost).Want(422, "INVALID_REQUEST")
		if !strings.Contains(string(r.Body), `"`+name+`"`) {
			t.Errorf("%s: %s", name, r.Body)
		}
	}
}
