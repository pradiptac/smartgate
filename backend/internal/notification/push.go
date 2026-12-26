package notification

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/booking"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
)

// EventPush sends a notification from the inbox to the phones of its reader.
const EventPush = "notification.push"

// eventAlarm does the same for an emergency. It has a queue of its own.
const eventAlarm = "emergency.push"

type pushPayload struct {
	NotificationID uuid.UUID `json:"notification_id"`
}

// Push is one message for several phones. It passes through Expo, Google and Apple and shows
// on locked screens, so it names no visitor. The app loads the rest.
type Push struct {
	Title string
	Body  string
	Data  map[string]string
}

// Pusher delivers push messages.
type Pusher interface {
	// Push returns the tokens that will never work again. It fails if no phone was reached
	// and trying again may help.
	Push(ctx context.Context, tokens []string, p Push) (dead []string, err error)
	Provider() string
}

// pushTitles says what happened, in words that anybody may see.
var pushTitles = map[string]string{
	booking.AboutRequest:   "Somebody would like to visit you",
	booking.AboutWaiting:   "A visit request still waits for you",
	forOther:               "A visit request needs an answer",
	booking.AboutCancelled: "A visit was cancelled",
	booking.AboutArrived:   "Your visitor has arrived",
	booking.AboutLeft:      "Your visitor has left",
	kindLate:               "A visitor has not left yet",
}

// notice is an entry in the inbox of somebody with an account.
type notice struct {
	userID uuid.UUID
	kind   string
	title  string
	body   string
	// about is the booking or the alert, and resource says which.
	resource string
	about    uuid.UUID
}

// inbox keeps a message for somebody with an account and arranges the push. It runs in the
// transaction of an attempt, and does nothing if an earlier attempt has done it.
func (s *Service) inbox(ctx context.Context, q *db.Queries, d outbox.Delivery, n notice) error {
	id := uuid.NewSHA1(d.ID, n.userID[:])
	added, err := q.InsertNotification(ctx, db.InsertNotificationParams{
		ID: id, TenantID: d.TenantID, UserID: n.userID, EventType: n.kind, Title: n.title, Body: n.body, ResourceType: &n.resource, ResourceID: n.about,
	})
	if err != nil {
		return fmt.Errorf("keep notification: %w", err)
	}
	if added == 0 || s.Phones == nil {
		return nil
	}
	event := EventPush
	if n.resource == anAlert {
		event = eventAlarm
	}
	// What happened hours ago is no longer worth an alarm.
	return outbox.Add(ctx, q, s.Box, outbox.Event{
		TenantID: d.TenantID, Type: event, Payload: pushPayload{NotificationID: id}, ExpiresAt: s.Now().Add(2 * time.Hour),
	})
}

func (s *Service) push(ctx context.Context, d outbox.Delivery) error {
	var in pushPayload
	if err := json.Unmarshal(d.Payload, &in); err != nil {
		return outbox.Permanent(fmt.Errorf("payload: %w", err))
	}
	if s.Phones == nil {
		return outbox.Permanent(errors.New(noProvider + phonePush))
	}
	if done, err := s.delivered(ctx, d, phonePush); done || err != nil {
		return err
	}
	var n db.GetNotificationRow
	var tokens []string
	if err := s.DB.InTenant(ctx, d.TenantID, func(q *db.Queries) (err error) {
		if n, err = q.GetNotification(ctx, db.GetNotificationParams{TenantID: d.TenantID, ID: in.NotificationID}); err != nil {
			return fmt.Errorf("find notification: %w", err)
		}
		if tokens, err = q.ListPushTokens(ctx, db.ListPushTokensParams{TenantID: d.TenantID, UserID: n.UserID, Now: s.Now()}); err != nil {
			return fmt.Errorf("list push tokens: %w", err)
		}
		return nil
	}); err != nil || len(tokens) == 0 {
		return err
	}
	message := Push{Title: pushTitles[n.EventType], Body: "Open GatePass to see it.", Data: map[string]string{"type": n.EventType}}
	switch {
	case n.ResourceType != nil && *n.ResourceType == anAlert:
		// Everybody has to read this at once, and it names no visitor.
		message.Title, message.Body = n.Title, n.Body
	case n.ResourceID != nil:
		message.Data["booking_id"] = n.ResourceID.String()
	}
	dead, sendErr := s.Phones.Push(ctx, tokens, message)
	s.log(ctx, d, phonePush, s.Phones.Provider(), "", sendErr)
	if len(dead) > 0 {
		if err := s.DB.InTenant(context.WithoutCancel(ctx), d.TenantID, func(q *db.Queries) error {
			return q.ForgetPushTokens(ctx, db.ForgetPushTokensParams{TenantID: d.TenantID, Tokens: dead})
		}); err != nil {
			slog.ErrorContext(ctx, "could not forget push tokens", "event_id", d.ID, "error", err)
		}
	}
	return sendErr
}

// ExpoPush sends through Expo, which passes the messages on to Apple and Google.
type ExpoPush struct {
	// URL is the address of Expo's push service.
	URL string
	// AccessToken is needed if the Expo project asks for one. Such a project refuses
	// messages from anybody else who has learned the token of a phone.
	AccessToken string
	Client      *http.Client
}

// ExpoPushURL is where Expo takes messages.
const ExpoPushURL = "https://exp.host/--/api/v2/push/send"

// Provider implements Pusher.
func (e *ExpoPush) Provider() string { return "expo" }

// Push implements Pusher.
func (e *ExpoPush) Push(ctx context.Context, tokens []string, p Push) ([]string, error) {
	body, err := json.Marshal(map[string]any{
		"to": tokens, "title": p.Title, "body": p.Body, "data": p.Data, "sound": "default", "priority": "high", "channelId": "visits", "ttl": int((2 * time.Hour).Seconds()),
	})
	if err != nil {
		return nil, fmt.Errorf("encode push: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.URL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("prepare push: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if e.AccessToken != "" {
		request.Header.Set("Authorization", "Bearer "+e.AccessToken)
	}
	response, err := e.Client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("push: %w", err)
	}
	defer response.Body.Close() //nolint:errcheck // Read only.
	if response.StatusCode != http.StatusOK {
		err := fmt.Errorf("push: the provider answered %d", response.StatusCode)
		if response.StatusCode < 500 && response.StatusCode != http.StatusTooManyRequests {
			return nil, outbox.Permanent(err)
		}
		return nil, err
	}
	// One ticket for each token, in the same order.
	var answer struct {
		Data []struct {
			Status  string `json:"status"`
			Details struct {
				Error string `json:"error"`
			} `json:"details"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&answer); err != nil || len(answer.Data) != len(tokens) {
		// They may have gone out. Sending them again would be worse than losing one.
		return nil, outbox.Permanent(errors.New("push: the provider's answer cannot be read"))
	}
	var dead []string
	reached, problem := false, ""
	for i, ticket := range answer.Data {
		switch {
		case ticket.Status == "ok":
			reached = true
		case ticket.Details.Error == "DeviceNotRegistered":
			dead = append(dead, tokens[i])
		default:
			problem = ticket.Details.Error
		}
	}
	if !reached && problem != "" {
		err = fmt.Errorf("push: refused as %q", problem)
		if problem != "MessageRateExceeded" {
			err = outbox.Permanent(err)
		}
	}
	return dead, err
}
