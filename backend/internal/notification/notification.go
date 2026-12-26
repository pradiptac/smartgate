// Package notification turns outbox events into messages and sends them.
package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/emergency"
	"github.com/pradiptac/smartgate/backend/internal/metrics"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

// Message is ready to send.
type Message struct {
	// ID is the same each time that one message is tried. A provider that can recognize a
	// repeated message is given it.
	ID      string
	To      string
	Subject string
	Body    string
}

// Sender delivers messages over one channel. Provider adapters implement it.
type Sender interface {
	// Send returns what the provider calls the message, if it says so.
	Send(context.Context, Message) (string, error)
	// Provider names the adapter in the delivery log.
	Provider() string
}

// Service handles outbox events.
type Service struct {
	DB    *database.DB
	Email Sender
	SMS   Sender
	// WhatsApp takes the messages about visits to a mobile number in place of SMS. It is nil:
	// no adapter exists, and one needs the consent of visitors and approved templates first.
	WhatsApp Sender
	// Phones is nil where no push provider is set up. The inbox in the app works without it.
	Phones      Pusher
	AdminWebURL string
	// VisitorWebURL, Box and Visitors serve messages about bookings.
	VisitorWebURL string
	Box           *secrets.Box
	Visitors      *visitor.Service
	Now           func() time.Time
}

// Handlers lists the events that this package handles.
func (s *Service) Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{
		contact.EventChallenge:         s.contactChallenge,
		auth.EventPasswordLink:         s.passwordLink,
		booking.EventTellHost:          s.tellHost,
		booking.EventTellVisitor:       s.tellVisitor,
		document.EventIdentityRejected: s.identityRejected,
		pass.EventTellVisitor:          s.tellPass,
		booking.EventLate:              s.tellLate,
		EventPush:                      s.push,
	}
}

// AlarmHandlers lists what must not wait behind other messages.
func (s *Service) AlarmHandlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{emergency.EventTell: s.tellAlert, eventAlarm: s.push}
}

// MessageTypes lists the events that send something to somebody.
func MessageTypes() []string {
	s := &Service{}
	return slices.Sorted(func(yield func(string) bool) {
		for _, handlers := range []map[string]outbox.Handler{s.Handlers(), s.AlarmHandlers()} {
			for name := range handlers {
				if !yield(name) {
					return
				}
			}
		}
	})
}

// CanRepeat tells whether a message can be sent again after all attempts have failed. The
// secret of a code or a password link is erased by then, and people ask for a new one.
func CanRepeat(eventType string) bool {
	return eventType != contact.EventChallenge && eventType != auth.EventPasswordLink
}

// codeChannel is how a code or a password link goes out.
func codeChannel(kind contact.Type) string {
	if kind == contact.Mobile {
		return SMS
	}
	return Email
}

func (s *Service) contactChallenge(ctx context.Context, d outbox.Delivery) error {
	var payload contact.ChallengePayload
	var secret contact.ChallengeSecret
	if err := decode(d, &payload, &secret); err != nil {
		return err
	}
	return s.send(ctx, d, codeChannel(payload.ContactType), Message{
		To:      secret.To,
		Subject: "Your verification code for " + payload.TenantName,
		Body: fmt.Sprintf("%s is your code to verify your contact details for a visit to %s. It works for 10 minutes. Do not share it.",
			secret.Code, payload.TenantName),
	})
}

func (s *Service) passwordLink(ctx context.Context, d outbox.Delivery) error {
	var payload auth.PasswordLinkPayload
	var secret auth.PasswordLinkSecret
	if err := decode(d, &payload, &secret); err != nil {
		return err
	}
	link := auth.PasswordLinkURL(s.AdminWebURL, secret.Token)
	message := Message{
		To:      secret.To,
		Subject: "Reset your GatePass password",
		Body: fmt.Sprintf("Use this link within 30 minutes to choose a new password for %s:\n\n%s\n\nIf you did not ask for this, ignore this message. Your password has not changed.",
			payload.TenantName, link),
	}
	if payload.Purpose == auth.Invitation {
		message.Subject = "Set up your GatePass account for " + payload.TenantName
		message.Body = fmt.Sprintf("You have been invited to GatePass for %s. Use this link within 7 days to choose a password:\n\n%s\n\nYour organization ID is %s. You will need it to sign in.",
			payload.TenantName, link, payload.TenantSlug)
	}
	return s.send(ctx, d, codeChannel(payload.ContactType), message)
}

func decode(d outbox.Delivery, payload, secret any) error {
	if err := json.Unmarshal(d.Payload, payload); err != nil {
		return outbox.Permanent(fmt.Errorf("payload: %w", err))
	}
	if err := json.Unmarshal(d.Secret, secret); err != nil {
		// The JSON error could quote the secret.
		return outbox.Permanent(errors.New("secret is missing or malformed"))
	}
	return nil
}

// Problem is why a message did not arrive, without what a provider wrote about it.
type Problem string

// The problems.
const (
	NoProvider Problem = "no_provider"
	Refused    Problem = "refused"
	Expired    Problem = "expired"
	Failed     Problem = "failed"
)

const noProvider, refusedRecipient = "no provider is configured for ", "recipient refused"

// ProblemOf reads the last error of an event.
func ProblemOf(lastError string) Problem {
	switch {
	case lastError == "expired":
		return Expired
	case strings.HasPrefix(lastError, noProvider):
		return NoProvider
	case lastError == refusedRecipient:
		return Refused
	}
	return Failed
}

// channel picks how a message about a visit goes to a kind of contact.
func (s *Service) channel(kind contact.Type) string {
	switch {
	case kind != contact.Mobile:
		return Email
	case s.WhatsApp != nil:
		return WhatsApp
	}
	return SMS
}

func (s *Service) send(ctx context.Context, d outbox.Delivery, channel string, m Message) error {
	sender := map[string]Sender{Email: s.Email, SMS: s.SMS, WhatsApp: s.WhatsApp}[channel]
	if sender == nil {
		return outbox.Permanent(errors.New(noProvider + channel))
	}
	if done, err := s.delivered(ctx, d, channel); done || err != nil {
		return err
	}
	m.ID = d.ID.String()
	id, err := sender.Send(ctx, m)
	s.log(ctx, d, channel, sender.Provider(), id, err)
	return err
}

// delivered finds a message that an earlier attempt has sent. Its worker died, or lost the
// database, before it could say so.
func (s *Service) delivered(ctx context.Context, d outbox.Delivery, channel string) (done bool, err error) {
	if d.Attempt <= 1 {
		return false, nil
	}
	err = s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) (err error) {
		done, err = q.WasDelivered(ctx, db.WasDeliveredParams{TenantID: d.TenantID, OutboxEventID: d.ID, Channel: channel})
		return err
	})
	if err != nil {
		return false, fmt.Errorf("look for an earlier delivery: %w", err)
	}
	return done, nil
}

// log keeps the outcome of an attempt.
func (s *Service) log(ctx context.Context, d outbox.Delivery, channel, provider, id string, sendErr error) {
	params := db.InsertNotificationDeliveryParams{
		TenantID: d.TenantID, OutboxEventID: d.ID, Channel: channel, Provider: provider, Attempt: d.Attempt, Status: "sent",
	}
	if id != "" {
		params.ProviderMessageID = &id
	}
	if sendErr != nil {
		text := sendErr.Error()
		params.Status, params.Error = "failed", &text
	}
	// The log must not decide the outcome: a message that went out is not sent again
	// because logging it failed.
	metrics.Message(channel, provider, sendErr)
	ctx = context.WithoutCancel(ctx) // A send that ran out of time is logged too.
	logErr := s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		return q.InsertNotificationDelivery(ctx, params)
	})
	if logErr != nil {
		slog.ErrorContext(ctx, "delivery not logged", "event_id", d.ID, "error", logErr)
	}
}
