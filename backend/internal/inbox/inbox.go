// Package inbox serves the notifications of the signed-in person, and keeps the address at
// which their phone gets push messages.
package inbox

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

const pageSize = 30

var tokenPattern = regexp.MustCompile(`^Expo(nent)?PushToken\[[A-Za-z0-9_:-]{8,200}\]$`)

// Service holds what the endpoints need.
type Service struct{ DB *database.DB }

// Routes serves everybody who is signed in, and each only their own.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/employee/notifications", httpx.Handler(s.list))
	r.Method(http.MethodPost, "/employee/notifications/read", httpx.Handler(s.read))
	r.Method(http.MethodPut, "/auth/push-token", httpx.Handler(s.setToken))
	r.Method(http.MethodDelete, "/auth/push-token", httpx.Handler(s.deleteToken))
}

type item struct {
	ID        uuid.UUID  `json:"id"`
	Type      string     `json:"type"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	BookingID *uuid.UUID `json:"booking_id"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type page struct {
	httpx.Page[item]
	Unread int64 `json:"unread"`
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	params := db.ListNotificationsParams{TenantID: p.TenantID, UserID: p.UserID, PageSize: pageSize + 1}
	var err error
	if params.BeforeTime, params.BeforeID, err = httpx.DecodeTimeCursor(r.URL.Query().Get("cursor")); err != nil {
		return err
	}
	out := page{Page: httpx.Page[item]{Items: []item{}}}
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListNotifications(r.Context(), params)
		if err != nil {
			return fmt.Errorf("list notifications: %w", err)
		}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[pageSize-1]
			out.NextCursor = httpx.EncodeCursor(last.CreatedAt.Format(time.RFC3339Nano), last.ID.String())
		}
		for _, n := range rows {
			entry := item{n.ID, n.EventType, n.Title, n.Body, n.ResourceID, n.ReadAt, n.CreatedAt}
			if n.ResourceType == nil || *n.ResourceType != "booking" {
				entry.BookingID = nil
			}
			out.Items = append(out.Items, entry)
		}
		if out.Unread, err = q.CountUnread(r.Context(), db.CountUnreadParams{TenantID: p.TenantID, UserID: p.UserID}); err != nil {
			return fmt.Errorf("count notifications: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// read marks what the person has seen. What came in since then stays unread.
func (s *Service) read(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Until time.Time `json:"until"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p := rbac.FromContext(r.Context())
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		return q.MarkNotificationsRead(r.Context(), db.MarkNotificationsReadParams{TenantID: p.TenantID, UserID: p.UserID, Until: in.Until})
	}); err != nil {
		return fmt.Errorf("mark notifications: %w", err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) setToken(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p := rbac.FromContext(r.Context())
	if p.ClientType != "employee_mobile" {
		return apperr.New(http.StatusForbidden, "FORBIDDEN", "Only the employee app gets push messages.")
	}
	problems := apperr.Problems{}
	problems.Check(tokenPattern.MatchString(in.Token), "token", "This is not a push token.")
	problems.Check(slices.Contains([]string{"ios", "android"}, in.Platform), "platform", "Unknown platform.")
	if err := problems.Err(); err != nil {
		return err
	}
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		if err := q.ReleasePushToken(r.Context(), in.Token); err != nil {
			return err
		}
		return q.SetPushToken(r.Context(), db.SetPushTokenParams{
			TenantID: p.TenantID, UserID: p.UserID, SessionID: p.SessionID, Token: in.Token, Platform: in.Platform,
		})
	}); err != nil {
		return fmt.Errorf("keep push token: %w", err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) deleteToken(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		return q.DeletePushToken(r.Context(), db.DeletePushTokenParams{TenantID: p.TenantID, SessionID: p.SessionID})
	}); err != nil {
		return fmt.Errorf("delete push token: %w", err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
