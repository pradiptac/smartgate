package notification

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/google/uuid"
)

// SMTP sends email.
type SMTP struct {
	Address  string
	Username string
	Password string
	From     string
	// AllowPlaintext permits a server without TLS. For a local mailbox only.
	AllowPlaintext bool
}

// Provider implements Sender.
func (s *SMTP) Provider() string { return "smtp" }

// Send implements Sender.
func (s *SMTP) Send(ctx context.Context, m Message) (string, error) {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return "", fmt.Errorf("sender address: %w", err)
	}
	if strings.ContainsAny(m.To, "\r\n") {
		return "", errors.New("recipient contains a line break")
	}
	host, _, err := net.SplitHostPort(s.Address)
	if err != nil {
		return "", fmt.Errorf("SMTP address: %w", err)
	}
	id := messageID(from, m)
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Address)
	if err != nil {
		return "", fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer conn.Close() //nolint:errcheck // Nothing useful can be done.
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return "", err
		}
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return "", fmt.Errorf("greet SMTP server: %w", err)
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return "", fmt.Errorf("start TLS: %w", err)
		}
	} else if !s.AllowPlaintext {
		return "", errors.New("SMTP server does not offer TLS")
	}
	if s.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, host)); err != nil {
			return "", fmt.Errorf("sign in to SMTP server: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return "", fmt.Errorf("sender refused: %w", err)
	}
	if err := client.Rcpt(m.To); err != nil {
		return "", errors.New(refusedRecipient) // The server's text can repeat the address.
	}
	body, err := client.Data()
	if err != nil {
		return "", fmt.Errorf("send message: %w", err)
	}
	if _, err := body.Write(format(from, id, m)); err != nil {
		return "", fmt.Errorf("send message: %w", err)
	}
	if err := body.Close(); err != nil {
		return "", fmt.Errorf("send message: %w", err)
	}
	// The message is accepted. A failed goodbye must not cause a second one.
	_ = client.Quit()
	return id, nil
}

// messageID is the same each time that one message is tried, so that mail programs can tell a
// second copy.
func messageID(from *mail.Address, m Message) string {
	_, domain, _ := strings.Cut(from.Address, "@")
	id := m.ID
	if id == "" {
		id = uuid.NewString()
	}
	return "<" + id + "@" + domain + ">"
}

func format(from *mail.Address, id string, m Message) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: <%s>\r\nSubject: %s\r\n", from, m.To, mime.QEncoding.Encode("utf-8", m.Subject))
	fmt.Fprintf(&b, "Date: %s\r\nMessage-ID: %s\r\n", time.Now().Format(time.RFC1123Z), id)
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	w := quotedprintable.NewWriter(&b)
	w.Write([]byte(strings.ReplaceAll(m.Body, "\n", "\r\n"))) //nolint:errcheck,gosec // A buffer never fails.
	w.Close()                                                 //nolint:errcheck,gosec // A buffer never fails.
	return b.Bytes()
}

// MailboxSMS delivers text messages to the development mailbox as email.
type MailboxSMS struct{ SMTP *SMTP }

// Provider implements Sender.
func (s *MailboxSMS) Provider() string { return "mailbox" }

// Send implements Sender.
func (s *MailboxSMS) Send(ctx context.Context, m Message) (string, error) {
	m.Subject = "SMS to " + m.To
	m.To = strings.TrimPrefix(m.To, "+") + "@sms.localhost"
	return s.SMTP.Send(ctx, m)
}
