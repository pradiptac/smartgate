// Package notification turns outbox events into messages and sends them.
package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/pradiptac/smartgate/backend/internal/auth"
	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/contact"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/document"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/pass"
	"github.com/pradiptac/smartgate/backend/internal/secrets"
	"github.com/pradiptac/smartgate/backend/internal/visitor"
)

// Message is ready to send.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender delivers messages over one channel. Provider adapters implement it.
type Sender interface {
	Send(context.Context, Message) error
	// Provider names the adapter in the delivery log.
	Provider() string
}

// Service handles outbox events.
type Service struct {
	DB    *database.DB
	Email Sender
	SMS   Sender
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
		EventPush:                      s.push,
	}
}

func (s *Service) contactChallenge(ctx context.Context, d outbox.Delivery) error {
	var payload contact.ChallengePayload
	var secret contact.ChallengeSecret
	if err := decode(d, &payload, &secret); err != nil {
		return err
	}
	return s.send(ctx, d, payload.ContactType, Message{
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
	return s.send(ctx, d, payload.ContactType, message)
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

func (s *Service) send(ctx context.Context, d outbox.Delivery, kind contact.Type, m Message) error {
	sender, channel := s.Email, "email"
	if kind == contact.Mobile {
		sender, channel = s.SMS, "sms"
	}
	if sender == nil {
		return outbox.Permanent(fmt.Errorf("no provider is configured for %s", channel))
	}
	err := sender.Send(ctx, m)
	s.log(ctx, d, channel, sender.Provider(), err)
	return err
}

// log keeps the outcome of an attempt.
func (s *Service) log(ctx context.Context, d outbox.Delivery, channel, provider string, sendErr error) {
	params := db.InsertNotificationDeliveryParams{
		TenantID: d.TenantID, OutboxEventID: d.ID, Channel: channel, Provider: provider, Attempt: d.Attempt, Status: "sent",
	}
	if sendErr != nil {
		text := sendErr.Error()
		params.Status, params.Error = "failed", &text
	}
	// The log must not decide the outcome: a message that went out is not sent again
	// because logging it failed.
	ctx = context.WithoutCancel(ctx) // A send that ran out of time is logged too.
	logErr := s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) error {
		return q.InsertNotificationDelivery(ctx, params)
	})
	if logErr != nil {
		slog.ErrorContext(ctx, "delivery not logged", "event_id", d.ID, "error", logErr)
	}
}
