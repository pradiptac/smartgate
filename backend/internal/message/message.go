// Package message lets administrators change what messages say and see what became of them.
package message

import (
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/notification"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const (
	pageSize   = 50
	maxSubject = 120
	// A text message is paid for in parts of about 150 characters.
	maxSMS  = 300
	maxText = 1000
	// moreAttempts is how often a message is tried after somebody asks for it again.
	moreAttempts = 8
)

// channels are those with a wording of their own.
var channels = []string{notification.Email, notification.SMS}

// Service holds what the endpoints need.
type Service struct {
	DB  *database.DB
	Now func() time.Time
}

// Routes serves administrators.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/admin/messages", httpx.Handler(s.list))
	r.Method(http.MethodPost, "/admin/messages/{messageID}/retry", httpx.Handler(s.retry))
	r.Method(http.MethodGet, "/admin/message-wordings", httpx.Handler(s.wordings))
	r.Method(http.MethodPut, "/admin/message-wordings/{key}/{channel}", httpx.Handler(s.setWording))
	r.Method(http.MethodDelete, "/admin/message-wordings/{key}/{channel}", httpx.Handler(s.dropWording))
}

type messageView struct {
	ID uuid.UUID `json:"id"`
	// Type and About say together what the message was.
	Type     string                `json:"type"`
	About    string                `json:"about"`
	State    string                `json:"state"`
	Channels []string              `json:"channels"`
	Attempts int32                 `json:"attempts"`
	Problem  *notification.Problem `json:"problem"`
	// NextAt is when the next attempt is due.
	NextAt    *time.Time `json:"next_at"`
	CanRetry  bool       `json:"can_retry"`
	CreatedAt time.Time  `json:"created_at"`
	EndedAt   *time.Time `json:"ended_at"`
}

var states = []string{"planned", "retrying", "sent", "dropped", "failed"}

// list shows what kind of message went out when, and not to whom or what it said.
func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	query := r.URL.Query()
	params := db.ListMessagesParams{TenantID: p.TenantID, EventTypes: notification.MessageTypes(), State: query.Get("state"), PageSize: pageSize + 1}
	if params.State != "" && !slices.Contains(states, params.State) {
		return apperr.Problems{"state": "Unknown state."}.Err()
	}
	var err error
	if params.BeforeTime, params.BeforeID, err = httpx.DecodeTimeCursor(query.Get("cursor")); err != nil {
		return err
	}
	var rows []db.ListMessagesRow
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		rows, err = q.ListMessages(r.Context(), params)
		return err
	}); err != nil {
		return fmt.Errorf("list messages: %w", err)
	}
	page := httpx.Page[messageView]{Items: []messageView{}}
	if len(rows) > pageSize {
		rows = rows[:pageSize]
		last := rows[pageSize-1]
		page.NextCursor = httpx.EncodeCursor(last.CreatedAt.Format(time.RFC3339Nano), last.ID.String())
	}
	for _, row := range rows {
		v := messageView{
			ID: row.ID, Type: row.EventType, About: row.About, State: row.State, Channels: row.Channels, Attempts: row.Attempts,
			CreatedAt: row.CreatedAt, EndedAt: row.FinishedAt,
		}
		if row.LastError != nil && row.State != "sent" {
			problem := notification.ProblemOf(*row.LastError)
			v.Problem = &problem
		}
		if row.FinishedAt == nil {
			v.NextAt = &row.AvailableAt
		}
		v.CanRetry = row.State == "failed" && notification.CanRepeat(row.EventType) && s.inTime(row.ExpiresAt)
		page.Items = append(page.Items, v)
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (s *Service) inTime(expires *time.Time) bool { return expires == nil || s.Now().Before(*expires) }

var (
	errNotFailed = apperr.Conflict("MESSAGE_NOT_FAILED", "Only a message that could not be sent can be tried again.")
	errTooLate   = apperr.Conflict("MESSAGE_TOO_LATE", "This message no longer makes sense, so it is not sent again.")
)

// retry gives a message that all attempts have failed another round. The worker looks again
// whether it is still true.
func (s *Service) retry(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	id, err := httpx.PathID(r, "messageID")
	if err != nil {
		return err
	}
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		m, err := q.LockMessage(r.Context(), db.LockMessageParams{TenantID: p.TenantID, ID: id, EventTypes: notification.MessageTypes()})
		switch {
		case database.IsNotFound(err):
			return apperr.NotFound
		case err != nil:
			return fmt.Errorf("find message: %w", err)
		case m.Status != "dead":
			return errNotFailed
		case !notification.CanRepeat(m.EventType) || !s.inTime(m.ExpiresAt):
			return errTooLate
		}
		if err := q.ReviveMessage(r.Context(), db.ReviveMessageParams{TenantID: p.TenantID, ID: id, Now: s.Now(), More: moreAttempts}); err != nil {
			return fmt.Errorf("revive message: %w", err)
		}
		return audit.Record(r.Context(), q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "message.retried", ResourceType: "message", ResourceID: id,
			After: map[string]any{"type": m.EventType, "attempts": m.Attempts},
		})
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type wordingView struct {
	Key          string             `json:"key"`
	Audience     string             `json:"audience"`
	Placeholders []string           `json:"placeholders"`
	Default      notification.Text  `json:"default"`
	Email        *notification.Text `json:"email"`
	SMS          *notification.Text `json:"sms"`
}

func (s *Service) wordings(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	var own []db.ListMessageTemplatesRow
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		own, err = q.ListMessageTemplates(r.Context(), p.TenantID)
		return err
	}); err != nil {
		return fmt.Errorf("list wordings: %w", err)
	}
	out := struct {
		Items []wordingView `json:"items"`
	}{}
	for _, known := range notification.Wordings {
		v := wordingView{Key: known.Key, Audience: "employee", Placeholders: known.Placeholders(), Default: known.Default}
		if known.Visitor {
			v.Audience = "visitor"
		}
		for _, row := range own {
			if row.EventType != known.Key {
				continue
			}
			text := view(row.Subject, row.Body)
			switch row.Channel {
			case notification.Email:
				v.Email = text
			case notification.SMS:
				v.SMS = text
			}
		}
		out.Items = append(out.Items, v)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func view(subject *string, body string) *notification.Text {
	t := notification.Text{Text: body}
	if subject != nil {
		t.Subject = *subject
	}
	return &t
}

func target(r *http.Request) (notification.Wording, string, error) {
	known, ok := notification.FindWording(chi.URLParam(r, "key"))
	channel := chi.URLParam(r, "channel")
	if !ok || !slices.Contains(channels, channel) {
		return known, "", apperr.NotFound
	}
	return known, channel, nil
}

func (s *Service) setWording(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	known, channel, err := target(r)
	if err != nil {
		return err
	}
	var in notification.Text
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	problems := apperr.Problems{}
	limit := maxText
	if channel == notification.SMS {
		limit, in.Subject = maxSMS, "" // Text messages have no subject.
	} else {
		in.Subject = problems.Text("subject", in.Subject, maxSubject)
	}
	in.Text = problems.Text("text", in.Text, limit)
	for field, text := range map[string]string{"subject": in.Subject, "text": in.Text} {
		if unknown := known.UnknownPlaceholder(text); unknown != "" {
			problems.Check(false, field, unknown+" is not a placeholder of this message.")
		}
	}
	if err := problems.Err(); err != nil {
		return err
	}
	var subject *string
	if in.Subject != "" {
		subject = &in.Subject
	}
	if err := s.change(r, p, known.Key, channel, &in, func(q *db.Queries) error {
		return q.SetMessageTemplate(r.Context(), db.SetMessageTemplateParams{TenantID: p.TenantID, EventType: known.Key, Channel: channel, Subject: subject, Body: in.Text})
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// dropWording goes back to the usual text.
func (s *Service) dropWording(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.SettingsManage, rbac.Resource{}); err != nil {
		return err
	}
	known, channel, err := target(r)
	if err != nil {
		return err
	}
	if err := s.change(r, p, known.Key, channel, nil, func(q *db.Queries) error {
		_, err := q.DropMessageTemplate(r.Context(), db.DropMessageTemplateParams{TenantID: p.TenantID, EventType: known.Key, Channel: channel})
		return err
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) change(r *http.Request, p *rbac.Principal, key, channel string, to *notification.Text, do func(*db.Queries) error) error {
	ctx := r.Context()
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		type state struct {
			Message string             `json:"message"`
			Channel string             `json:"channel"`
			Wording *notification.Text `json:"wording"`
		}
		before := state{key, channel, nil}
		old, err := q.FindMessageTemplate(ctx, db.FindMessageTemplateParams{TenantID: p.TenantID, EventType: key, Channel: channel})
		if err == nil {
			before.Wording = view(old.Subject, old.Body)
		} else if !database.IsNotFound(err) {
			return fmt.Errorf("find wording: %w", err)
		}
		if err := do(q); err != nil {
			return fmt.Errorf("change wording: %w", err)
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "settings.message_wording_updated", ResourceType: "tenant", ResourceID: p.TenantID,
			Before: before, After: state{key, channel, to},
		})
	})
}
