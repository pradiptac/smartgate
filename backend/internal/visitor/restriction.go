package visitor

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/httpx"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
)

// Kinds of entry on the restriction list.
const (
	// Blocked keeps somebody out.
	Blocked = "blocked"
	// Watch asks whoever is at the gate to call somebody first.
	Watch = "watch"
)

// withdrawn is what the history of a pass says. The reason for the restriction stays on
// the list, which few people can read.
const withdrawn = "Put on the restriction list"

type restriction struct {
	// VisitorID, or else one contact of somebody who may not have visited yet.
	VisitorID *uuid.UUID `json:"visitor_id"`
	Mobile    *string    `json:"mobile"`
	Email     *string    `json:"email"`
	Type      string     `json:"type"`
	Reason    string     `json:"reason"`
	EndsAt    *time.Time `json:"ends_at"`
}

// restrict puts somebody on the list of the whole tenant. Blocking them also withdraws the
// passes that they already have, and returns how many.
func (s *Service) restrict(ctx context.Context, p *rbac.Principal, in restriction) (id uuid.UUID, passes int, err error) {
	if err := p.Require(rbac.VisitorRestrict, rbac.Resource{}); err != nil {
		return id, 0, err
	}
	problems, now := apperr.Problems{}, s.Now()
	in.Reason = problems.Text("reason", in.Reason, 300)
	problems.Check(slices.Contains([]string{Blocked, Watch}, in.Type), "type", "Choose what should happen.")
	problems.Check(in.EndsAt == nil || in.EndsAt.After(now), "ends_at", "Choose a day that is still ahead.")
	contacts := s.clean(problems, p.TenantID, &Details{FullName: "x", Mobile: in.Mobile, Email: in.Email})
	given := len(contacts)
	if in.VisitorID != nil {
		given++
	}
	problems.Check(given == 1, "visitor_id", "Name one visitor, one mobile number or one email address.")
	if err := problems.Err(); err != nil {
		return id, 0, err
	}
	params := db.InsertRestrictionParams{
		TenantID: p.TenantID, VisitorID: in.VisitorID, RestrictionType: in.Type, Reason: in.Reason, CreatedBy: p.UserID, EndsAt: in.EndsAt, Now: now,
	}
	if in.VisitorID == nil {
		hint := mask(contacts[0])
		params.ContactHmac, params.ContactHint = contacts[0].hash, &hint
	}
	err = s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		if in.VisitorID != nil {
			if _, err := s.find(ctx, q, p, rbac.VisitorRestrict, *in.VisitorID); err != nil {
				return err
			}
		}
		if id, err = q.InsertRestriction(ctx, params); err != nil {
			return fmt.Errorf("insert restriction: %w", err)
		}
		if in.Type == Blocked {
			if passes, err = s.withdrawPasses(ctx, q, p); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "visitor.restricted", ResourceType: "restriction", ResourceID: id,
			After: map[string]any{"visitor_id": in.VisitorID, "type": in.Type, "ends_at": in.EndsAt, "passes_withdrawn": passes},
		})
	})
	return id, passes, err
}

func (s *Service) withdrawPasses(ctx context.Context, q *db.Queries, p *rbac.Principal) (count int, err error) {
	ids, err := q.ListBlockedPasses(ctx, db.ListBlockedPassesParams{TenantID: p.TenantID, Now: s.Now()})
	if err != nil {
		return 0, fmt.Errorf("list passes: %w", err)
	}
	for _, id := range ids {
		done, err := s.Passes.Withdraw(ctx, q, p.TenantID, id, withdrawn, p.UserID)
		if err != nil {
			return 0, err
		}
		if done {
			count++
		}
	}
	return count, nil
}

// lift takes an entry off the list. It stays visible as a past one.
func (s *Service) lift(ctx context.Context, p *rbac.Principal, id uuid.UUID) error {
	if err := p.Require(rbac.VisitorRestrict, rbac.Resource{}); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		n, err := q.LiftRestriction(ctx, db.LiftRestrictionParams{TenantID: p.TenantID, ID: id, LiftedBy: p.UserID, Now: s.Now()})
		if err != nil {
			return fmt.Errorf("lift restriction: %w", err)
		}
		if n == 0 {
			return apperr.NotFound
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: p.TenantID, UserID: p.UserID, Action: "visitor.restriction_lifted", ResourceType: "restriction", ResourceID: id,
		})
	})
}

type restrictionView struct {
	ID        uuid.UUID  `json:"id"`
	VisitorID *uuid.UUID `json:"visitor_id"`
	FullName  *string    `json:"full_name"`
	// Contact is masked: only a hash of it is stored.
	Contact   *string    `json:"contact"`
	Type      string     `json:"type"`
	Reason    string     `json:"reason"`
	CreatedBy string     `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	EndsAt    *time.Time `json:"ends_at"`
	LiftedBy  *string    `json:"lifted_by"`
	LiftedAt  *time.Time `json:"lifted_at"`
}

func (s *Service) restrictions(w http.ResponseWriter, r *http.Request) error {
	p := rbac.FromContext(r.Context())
	if err := p.Require(rbac.VisitorRestrict, rbac.Resource{}); err != nil {
		return err
	}
	query := r.URL.Query()
	params := db.ListRestrictionsParams{TenantID: p.TenantID, IncludePast: query.Get("include_past") == "true", Now: s.Now(), PageSize: pageSize + 1}
	if text := query.Get("visitor_id"); text != "" {
		id, err := uuid.Parse(text)
		if err != nil {
			return apperr.Problems{"visitor_id": "This is not a valid ID."}.Err()
		}
		params.VisitorID = &id
	}
	var err error
	if params.BeforeTime, params.BeforeID, err = httpx.DecodeTimeCursor(query.Get("cursor")); err != nil {
		return err
	}
	page := httpx.Page[restrictionView]{Items: []restrictionView{}}
	err = s.DB.InTenant(r.Context(), p.TenantID, func(q *db.Queries) error {
		rows, err := q.ListRestrictions(r.Context(), params)
		if err != nil {
			return fmt.Errorf("list restrictions: %w", err)
		}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[pageSize-1]
			page.NextCursor = httpx.EncodeCursor(last.CreatedAt.Format(time.RFC3339Nano), last.ID.String())
		}
		for _, row := range rows {
			page.Items = append(page.Items, restrictionView{
				ID: row.ID, VisitorID: row.VisitorID, FullName: row.FullName, Contact: row.ContactHint, Type: row.RestrictionType, Reason: row.Reason,
				CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, EndsAt: row.EndsAt, LiftedBy: row.LiftedBy, LiftedAt: row.LiftedAt,
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, page)
	return nil
}

func (s *Service) handleRestrict(w http.ResponseWriter, r *http.Request) error {
	var in restriction
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	id, passes, err := s.restrict(r.Context(), rbac.FromContext(r.Context()), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "passes_withdrawn": passes})
	return nil
}

func (s *Service) handleLift(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.lift(r.Context(), rbac.FromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
