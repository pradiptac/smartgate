package notification_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/notification"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

// mailbox is a minimal SMTP server that keeps what it receives.
type mailbox struct {
	address string
	mu      sync.Mutex
	raw     []string
}

func newMailbox(t *testing.T, refuse bool) *mailbox {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	testkit.Must(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	m := &mailbox{address: listener.Addr().String()}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go m.serve(conn, refuse)
		}
	}()
	return m
}

func (m *mailbox) serve(conn net.Conn, refuse bool) {
	defer conn.Close() //nolint:errcheck // Test server.
	reply := func(text string) { _, _ = fmt.Fprintf(conn, "%s\r\n", text) }
	reply("220 test")
	lines := bufio.NewScanner(conn)
	for lines.Scan() {
		switch verb, _, _ := strings.Cut(strings.ToUpper(lines.Text()), " "); verb {
		case "EHLO":
			reply("250 test")
		case "RCPT":
			if refuse {
				reply("550 no such mailbox: visitor@example.com")
				continue
			}
			reply("250 ok")
		case "DATA":
			reply("354 go on")
			var b strings.Builder
			for lines.Scan() && lines.Text() != "." {
				b.WriteString(strings.TrimPrefix(lines.Text(), ".") + "\r\n") // Undo dot-stuffing.
			}
			m.mu.Lock()
			m.raw = append(m.raw, b.String())
			m.mu.Unlock()
			reply("250 ok")
		case "QUIT":
			reply("221 bye")
			return
		default:
			reply("250 ok")
		}
	}
}

func (m *mailbox) last(t *testing.T) (header mail.Header, body string) {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.raw) == 0 {
		t.Fatal("no message arrived")
	}
	message, err := mail.ReadMessage(strings.NewReader(m.raw[len(m.raw)-1]))
	testkit.Must(t, err)
	text, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	testkit.Must(t, err)
	return message.Header, string(text)
}

func worker(e *testkit.Env, smtp *notification.SMTP, sms notification.Sender) *outbox.Worker {
	service := &notification.Service{DB: e.Worker, Email: smtp, SMS: sms, AdminWebURL: "https://admin.example", Now: e.Clock.Now}
	return &outbox.Worker{DB: e.Worker, Box: e.Box, Now: e.Clock.Now, Log: slog.New(slog.DiscardHandler), Handlers: service.Handlers()}
}

func deliver(t *testing.T, e *testkit.Env, w *outbox.Worker) {
	t.Helper()
	e.Clock.Advance(time.Minute)
	_, err := w.RunOnce(context.Background())
	testkit.Must(t, err)
}

func delivery(t *testing.T, e *testkit.Env, channel string) (status string, problem *string) {
	t.Helper()
	testkit.Must(t, e.Owner.QueryRow(context.Background(),
		"SELECT status, error FROM notification_deliveries WHERE channel = $1 ORDER BY attempt DESC LIMIT 1", channel).Scan(&status, &problem))
	return status, problem
}

// The code in the message is the code that the API accepts.
func TestVisitorCodeArrives(t *testing.T) {
	t.Parallel()
	for kind, value := range map[string]string{"email": "visitor@example.com", "mobile": "9876543210"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			e := testkit.New(t)
			e.NewTenant(t, "acme")
			box := newMailbox(t, false)
			smtp := &notification.SMTP{Address: box.address, From: "GatePass <no-reply@gatepass.example>", AllowPlaintext: true}
			w := worker(e, smtp, &notification.MailboxSMS{SMTP: smtp})
			deliver(t, e, w) // The administrator's invitation.

			var challenge struct {
				ID string `json:"challenge_id"`
			}
			e.Do(t, http.MethodPost, "/auth/visitor/challenge", map[string]string{"tenant": "acme", "type": kind, "value": value}).Want(201, "").Decode(&challenge)
			deliver(t, e, w)
			header, body := box.last(t)
			code := regexp.MustCompile(`\b\d{6}\b`).FindString(body)
			if to := map[string]string{"email": "<visitor@example.com>", "mobile": "<919876543210@sms.localhost>"}[kind]; header.Get("To") != to {
				t.Errorf("sent to %s", header.Get("To"))
			}
			e.Do(t, http.MethodPost, "/auth/visitor/verify", map[string]string{"tenant": "acme", "challenge_id": challenge.ID, "code": code}).Want(200, "")
			if status, _ := delivery(t, e, map[string]string{"email": "email", "mobile": "sms"}[kind]); status != "sent" {
				t.Errorf("logged as %s", status)
			}
		})
	}
}

func TestInvitationLinkWorks(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.NewTenant(t, "acme")
	box := newMailbox(t, false)
	deliver(t, e, worker(e, &notification.SMTP{Address: box.address, From: "no-reply@gatepass.example", AllowPlaintext: true}, nil))
	_, body := box.last(t)
	// The token is in the fragment, which browsers do not send to any server.
	match := regexp.MustCompile(`https://admin\.example/set-password#token=(\S+)`).FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("no link in %q", body)
	}
	e.Do(t, http.MethodPost, "/auth/password/set", map[string]string{"token": match[1], "password": "a long enough password"}).Want(204, "")
}

func TestFailuresAreLoggedWithoutTheAddress(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ refuse, plaintext bool }{"refused": {true, true}, "no TLS": {false, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := testkit.New(t)
			e.NewTenant(t, "acme")
			box := newMailbox(t, test.refuse)
			deliver(t, e, worker(e, &notification.SMTP{Address: box.address, From: "no-reply@gatepass.example", AllowPlaintext: test.plaintext}, nil))
			status, problem := delivery(t, e, "email")
			if status != "failed" || problem == nil || strings.Contains(*problem, "@") {
				t.Errorf("logged as %s, %v", status, problem)
			}
			var event string
			testkit.Must(t, e.Owner.QueryRow(context.Background(), "SELECT status FROM outbox_events").Scan(&event))
			if event != "pending" {
				t.Errorf("event is %s, want a retry", event)
			}
		})
	}
}

func TestTextMessageWithoutProviderIsDead(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.NewTenant(t, "acme")
	e.Do(t, http.MethodPost, "/auth/visitor/challenge", map[string]string{"tenant": "acme", "type": "mobile", "value": "9876543210"}).Want(201, "")
	box := newMailbox(t, false)
	deliver(t, e, worker(e, &notification.SMTP{Address: box.address, From: "no-reply@gatepass.example", AllowPlaintext: true}, nil))
	var status string
	testkit.Must(t, e.Owner.QueryRow(context.Background(), "SELECT status FROM outbox_events WHERE payload ->> 'contact_type' = 'mobile'").Scan(&status))
	if status != "dead" {
		t.Errorf("event is %s", status)
	}
}

func TestHeaderInjectionIsRefused(t *testing.T) {
	t.Parallel()
	box := newMailbox(t, false)
	smtp := &notification.SMTP{Address: box.address, From: "no-reply@gatepass.example", AllowPlaintext: true}
	if _, err := smtp.Send(t.Context(), notification.Message{To: "a@example.com\r\nBcc: b@example.com", Subject: "x"}); err == nil {
		t.Error("a recipient with a line break was accepted")
	}
	_, err := smtp.Send(t.Context(), notification.Message{To: "a@example.com", Subject: "Visit\r\nBcc: b@example.com", Body: ".\r\nstill here"})
	testkit.Must(t, err)
	header, body := box.last(t)
	if header.Get("Bcc") != "" || !strings.Contains(body, "still here") {
		t.Errorf("header %v, body %q", header, body)
	}
}

// Mail programs and servers recognize a second copy by its ID.
func TestARepeatedMessageKeepsItsID(t *testing.T) {
	t.Parallel()
	box := newMailbox(t, false)
	smtp := &notification.SMTP{Address: box.address, From: "no-reply@gatepass.example", AllowPlaintext: true}
	for _, test := range []struct{ id, want string }{{"one", "<one@gatepass.example>"}, {"one", "<one@gatepass.example>"}, {"two", "<two@gatepass.example>"}} {
		id, err := smtp.Send(t.Context(), notification.Message{ID: test.id, To: "a@example.com", Subject: "x"})
		testkit.Must(t, err)
		if header, _ := box.last(t); id != test.want || header.Get("Message-Id") != test.want {
			t.Errorf("sent as %s, header %s", id, header.Get("Message-Id"))
		}
	}
}
