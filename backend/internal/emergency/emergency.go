// Package emergency tells the people at a location what to do. It adds to a fire alarm and
// to calling for help, and replaces neither.
package emergency

import (
	"context"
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
	"github.com/pradiptac/smartgate/backend/internal/ratelimit"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

// EventTell takes an alert to one person in one way.
const EventTell = "emergency.tell"

// Tell is the payload of EventTell. One of the people is set.
type Tell struct {
	AlertID    uuid.UUID `json:"alert_id"`
	UserID     uuid.UUID `json:"user_id"`
	EmployeeID uuid.UUID `json:"employee_id"`
	VisitorID  uuid.UUID `json:"visitor_id"`
	By         string    `json:"by"`
}

// Ways to reach somebody. The query SendAlert writes them.
const (
	ByApp     = "app"
	ByAccount = "account"
	ByEmail   = "email"
	BySMS     = "sms"
	ByContact = "contact"
)

// Kinds of alert.
const (
	Emergency = "emergency"
	AllClear  = "all_clear"
)

const (
	maxMessage = 300
	// staleAfter ends the attempts. An alarm that arrives much later does harm.
	staleAfter = time.Hour
)

var (
	alerts     = ratelimit.Rule{Name: "emergency-alert", Limit: 20, Window: 10 * time.Minute}
	errKey     = apperr.New(http.StatusBadRequest, "MALFORMED_REQUEST", "Send an Idempotency-Key of 8 to 200 characters.")
	errKeyUsed = apperr.New(http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "This key was used for another request.")
)

// Service holds what the endpoints need.
type Service struct {
	DB      *database.DB
	Limiter *ratelimit.Limiter
	Now     func() time.Time
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/gate/emergency-alerts", httpx.Handler(s.list))
	r.Method(http.MethodPost, "/gate/emergency-alerts", httpx.Handler(s.send))
}

type alertView struct {
	ID           uuid.UUID `json:"id"`
	Kind         string    `json:"kind"`
	Message      string    `json:"message"`
	LocationID   uuid.UUID `json:"location_id"`
	LocationName string    `json:"location_name"`
	Timezone     string    `json:"timezone"`
	SentBy       string    `json:"sent_by"`
	Staff        int32     `json:"staff"`
	Visitors     int32     `json:"visitors"`
	At           time.Time `json:"at"`
}

// list shows the latest alerts to everybody who may open the emergency register.
func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.CanSomewhere(rbac.EmergencyRead) {
		return apperr.Forbidden
	}
	where := p.Grants.Around(rbac.EmergencyRead)
	out := struct {
		Items []alertView `json:"items"`
	}{Items: []alertView{}}
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListAlerts(r.Context(), db.ListAlertsParams{
			TenantID: p.TenantID, Everywhere: where.Everywhere, InLocations: where.Locations, InCompanies: where.Companies,
		})
		for _, a := range rows {
			out.Items = append(out.Items, alertView{a.ID, a.Kind, a.Message, a.LocationID, a.LocationName, a.Timezone, a.SentBy, a.Staff, a.Visitors, a.CreatedAt})
		}
		return err
	}); err != nil {
		return fmt.Errorf("list alerts: %w", err)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type request struct {
	LocationID uuid.UUID `json:"location_id"`
	Kind       string    `json:"kind"`
	Message    string    `json:"message"`
}

type sent struct {
	ID       uuid.UUID `json:"id"`
	Staff    int32     `json:"staff"`
	Visitors int32     `json:"visitors"`
	At       time.Time `json:"at"`
}

// send queues an alert for everybody it concerns. A repeated request finds the first one,
// because somebody in a hurry presses twice.
func (s *Service) send(w http.ResponseWriter, r *http.Request) error {
	var in request
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p, key := rbac.FromContext(r.Context()), r.Header.Get("Idempotency-Key")
	if !p.Grants.CanSomewhere(rbac.EmergencyAlert) {
		return apperr.Forbidden
	}
	if len(key) < 8 || len(key) > 200 {
		return errKey
	}
	problems := apperr.Problems{}
	in.Message = problems.Text("message", in.Message, maxMessage)
	problems.Check(slices.Contains([]string{Emergency, AllClear}, in.Kind), "kind", "Choose an emergency or the all-clear.")
	if err := problems.Err(); err != nil {
		return err
	}
	if err := s.Limiter.Check(r.Context(), alerts, p.UserID.String()); err != nil {
		return err
	}
	var out sent
	err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		out, err = s.queue(r.Context(), q, p, in, key)
		return err
	})
	if database.IsUniqueViolation(err, "emergency_alerts_key") {
		out, err = s.first(r.Context(), p, in, key)
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Service) queue(ctx context.Context, q *db.Queries, p *rbac.Principal, in request, key string) (sent, error) {
	place, err := q.GetLocationResource(ctx, db.GetLocationResourceParams{TenantID: p.TenantID, ID: in.LocationID})
	if database.IsNotFound(err) {
		return sent{}, apperr.NotFound
	}
	if err != nil {
		return sent{}, fmt.Errorf("find location: %w", err)
	}
	if err := p.Require(rbac.EmergencyAlert, rbac.Resource{CompanyID: place.CompanyID, LocationID: in.LocationID}); err != nil {
		return sent{}, err
	}
	out := sent{ID: uuid.New(), At: s.Now()}
	n, err := q.SendAlert(ctx, db.SendAlertParams{
		TenantID: p.TenantID, LocationID: in.LocationID, EventType: EventTell, ID: out.ID, Kind: in.Kind, Message: in.Message, SentBy: p.UserID,
		IdempotencyKey: key, Now: out.At, ExpiresAt: out.At.Add(staleAfter),
	})
	if err != nil {
		return sent{}, fmt.Errorf("send alert: %w", err)
	}
	out.Staff, out.Visitors = n.Staff, n.Visitors
	return out, audit.Record(ctx, q, audit.Event{
		TenantID: p.TenantID, UserID: p.UserID, Action: "emergency.alert_sent", ResourceType: "location", ResourceID: in.LocationID,
		After: map[string]any{"alert_id": out.ID, "kind": in.Kind, "message": in.Message, "staff": n.Staff, "visitors": n.Visitors},
	})
}

func (s *Service) first(ctx context.Context, p *rbac.Principal, in request, key string) (out sent, err error) {
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		a, err := q.FindAlertByKey(ctx, db.FindAlertByKeyParams{TenantID: p.TenantID, SentBy: p.UserID, IdempotencyKey: key})
		if err != nil {
			return fmt.Errorf("find earlier alert: %w", err)
		}
		if a.LocationID != in.LocationID || a.Kind != in.Kind || a.Message != in.Message {
			return errKeyUsed
		}
		out = sent{a.ID, a.Staff, a.Visitors, a.CreatedAt}
		return nil
	})
	return out, err
}
