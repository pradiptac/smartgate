package entitlement

import (
	"context"
	"fmt"
	"net/http"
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

// Service holds what the endpoint needs.
type Service struct {
	DB  *database.DB
	Now func() time.Time
}

// Routes serves staff.
func (s *Service) Routes(r chi.Router) {
	r.Method(http.MethodGet, "/admin/subscription", httpx.Handler(s.show))
}

// Limit is how much of something a tenant uses.
type Limit struct {
	Key  Key   `json:"key"`
	Used int64 `json:"used"`
	// Included is nil without a limit. It has the unit of Used, so storage is in bytes.
	Included *int64 `json:"included"`
	// Firm limits stop what would go beyond them. The others are only shown.
	Firm bool `json:"firm"`
}

// Feature is something that a plan includes or not.
type Feature struct {
	Key      Key  `json:"key"`
	Included bool `json:"included"`
}

// Month is how many visitors came in.
type Month struct {
	Month    string `json:"month"`
	Visitors int64  `json:"visitors"`
}

// Overview is a subscription with what has been used of it.
type Overview struct {
	State      State      `json:"state"`
	Plan       *string    `json:"plan"`
	EndsAt     *time.Time `json:"ends_at"`
	GraceUntil *time.Time `json:"grace_until"`
	Limits     []Limit    `json:"limits"`
	Features   []Feature  `json:"features"`
	Months     []Month    `json:"months"`
}

// Describe collects what a customer, or whoever writes the bill, wants to know.
func Describe(ctx context.Context, q *db.Queries, tenantID uuid.UUID, now time.Time) (Overview, error) {
	p, err := Load(ctx, q, tenantID, now)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{State: p.State, Limits: []Limit{}, Features: []Feature{}, Months: []Month{}}
	if p.State != Unlimited {
		out.Plan, out.EndsAt, out.GraceUntil = &p.Name, &p.EndsAt, &p.GraceUntil
	}
	usage, err := q.ListUsage(ctx)
	if err != nil {
		return out, fmt.Errorf("list usage: %w", err)
	}
	used := map[Key]int64{}
	for _, u := range usage {
		used[Key(u.Key)] = u.Used
	}
	months, err := q.ListVisitorMonths(ctx, db.ListVisitorMonthsParams{TenantID: tenantID, Now: now})
	if err != nil {
		return out, fmt.Errorf("list visitors by month: %w", err)
	}
	for _, m := range months {
		out.Months = append(out.Months, Month{m.Month.Time.Format("2006-01"), m.Visitors})
	}
	if len(months) > 0 {
		used[MonthlyVisitors] = months[0].Visitors
	}
	for _, key := range limits {
		l := Limit{Key: key, Used: used[key], Firm: slices.Contains(firm, key)}
		if included, limited := p.Limit(key); limited {
			if key == StorageGB {
				included *= gigabyte
			}
			l.Included = &included
		}
		out.Limits = append(out.Limits, l)
	}
	for _, key := range working {
		out.Features = append(out.Features, Feature{key, p.Includes(key)})
	}
	return out, nil
}

func (s *Service) show(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if !p.Grants.Can(rbac.BillingManage, rbac.Resource{}) {
		return apperr.Forbidden
	}
	var out Overview
	if err := s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) (err error) {
		out, err = Describe(r.Context(), q, p.TenantID, s.Now())
		return err
	}); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}
