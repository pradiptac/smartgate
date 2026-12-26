// Package entitlement decides what a tenant's subscription allows. Everything that depends on
// a plan asks here. See ADR-0015.
package entitlement

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/apperr"
	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
)

// Key names something that a plan limits or includes.
type Key string

// What can be counted. The names are those of the view tenant_usage.
const (
	Employees Key = "max_employees"
	Locations Key = "max_locations"
	Gates     Key = "max_gates"
	Operators Key = "max_operators"
	// MonthlyVisitors and StorageGB never stop anybody: a visitor must not be turned away, or
	// left out of the register, because of a bill. More than the plan includes is only shown.
	MonthlyVisitors Key = "monthly_visitors"
	StorageGB       Key = "storage_gb"
)

// What is included or not.
const (
	AdvancedReports Key = "advanced_reports"
	CustomBranding  Key = "custom_branding"
	// The product has none of these yet, except that a dedicated deployment is an agreement.
	APIAccess            Key = "api_access"
	HardwareIntegrations Key = "hardware_integrations"
	DedicatedDeployment  Key = "dedicated_deployment"
)

var (
	limits   = []Key{Employees, Locations, Gates, Operators, MonthlyVisitors, StorageGB}
	firm     = []Key{Employees, Locations, Gates, Operators}
	features = []Key{AdvancedReports, CustomBranding, APIAccess, HardwareIntegrations, DedicatedDeployment}
	// working are the features that a customer can already use.
	working = []Key{AdvancedReports, CustomBranding}
)

const gigabyte = 1_000_000_000

// State says how a subscription stands at some moment.
type State string

// A tenant without a subscription has no limits: a dedicated deployment, or development.
const (
	Unlimited State = "unlimited"
	Trial     State = "trial"
	Active    State = "active"
	// Grace is the time after the end in which nothing changes yet.
	Grace State = "grace"
	// Ended keeps every record and lets people out, but nothing new begins.
	Ended State = "ended"
)

// Plan is what a tenant may do now.
type Plan struct {
	Name  string
	State State
	// EndsAt is when the paid time ends, and GraceUntil when the consequences begin.
	EndsAt     time.Time
	GraceUntil time.Time
	// values has nil for no limit. Features are 1 or 0.
	values map[Key]*int64
}

// Errors that say why a plan stops something.
var (
	ErrEnded       = apperr.New(http.StatusForbidden, "SUBSCRIPTION_ENDED", "Your organization's GatePass subscription has ended, so nothing new can be added. Records stay available, and people with a pass can still come in and leave. Ask an administrator to renew it.")
	errNotIncluded = apperr.New(http.StatusForbidden, "NOT_IN_PLAN", "Your organization's plan does not include this. An administrator can ask for a larger plan.")
)

// Load reads the plan of a tenant.
func Load(ctx context.Context, q *db.Queries, tenantID uuid.UUID, now time.Time) (Plan, error) {
	row, err := q.GetSubscription(ctx, tenantID)
	if database.IsNotFound(err) {
		return Plan{State: Unlimited}, nil
	}
	if err != nil {
		return Plan{}, fmt.Errorf("find subscription: %w", err)
	}
	p := Plan{Name: row.Name, EndsAt: row.CurrentPeriodEnd, GraceUntil: row.CurrentPeriodEnd}
	if row.GraceUntil != nil {
		p.GraceUntil = *row.GraceUntil
	}
	p.State = state(row.Status, p.EndsAt, p.GraceUntil, now)
	if p.values, err = decode(row.Entitlements); err != nil {
		return Plan{}, fmt.Errorf("plan %s: %w", row.Code, err)
	}
	overrides, err := q.ListEntitlementOverrides(ctx, db.ListEntitlementOverridesParams{TenantID: tenantID, SubscriptionID: row.ID})
	if err != nil {
		return Plan{}, fmt.Errorf("list exceptions of the plan: %w", err)
	}
	for _, o := range overrides {
		p.values[Key(o.EntitlementKey)] = o.LimitValue
	}
	return p, nil
}

// state needs no job that runs at the right moment: time itself ends a subscription.
func state(status string, ends, grace, now time.Time) State {
	switch {
	case status == "suspended" || status == "cancelled":
		return Ended
	case status != "past_due" && now.Before(ends):
		if status == "trialing" {
			return Trial
		}
		return Active
	case now.Before(grace):
		return Grace
	}
	return Ended
}

// Limit returns how much of something is included. The second result is false without a limit.
func (p Plan) Limit(key Key) (int64, bool) {
	if value := p.values[key]; value != nil {
		return *value, true
	}
	return 0, false
}

// Includes says whether a feature can be used. A plan has to name what it includes.
func (p Plan) Includes(feature Key) bool {
	if p.State == Unlimited {
		return true
	}
	value, named := p.values[feature]
	return named && (value == nil || *value > 0)
}

// Open stops what begins something new after the subscription has ended.
func Open(ctx context.Context, q *db.Queries, tenantID uuid.UUID, now time.Time) error {
	p, err := Load(ctx, q, tenantID, now)
	if err != nil {
		return err
	}
	if p.State == Ended {
		return ErrEnded
	}
	return nil
}

// Need stops the use of a feature that the plan does not include.
func Need(ctx context.Context, q *db.Queries, tenantID uuid.UUID, now time.Time, feature Key) error {
	p, err := Load(ctx, q, tenantID, now)
	if err != nil {
		return err
	}
	if !p.Includes(feature) {
		return errNotIncluded
	}
	return nil
}

// Within runs a change in the caller's transaction and undoes it, by returning an error, if it
// takes the tenant over a limit. Whoever is over the limit already, because the plan became
// smaller, keeps what there is and can change it, but cannot add to it.
func Within(ctx context.Context, q *db.Queries, tenantID uuid.UUID, now time.Time, change func() error, keys ...Key) error {
	// One change after another, or two at once could each take the last free place.
	if err := q.LockUsage(ctx, tenantID); err != nil {
		return fmt.Errorf("lock usage: %w", err)
	}
	before := map[Key]int64{}
	for _, key := range keys {
		used, err := q.GetUsage(ctx, string(key))
		if err != nil {
			return fmt.Errorf("count %s: %w", key, err)
		}
		before[key] = used
	}
	if err := change(); err != nil {
		return err
	}
	for _, key := range keys {
		used, err := q.GetUsage(ctx, string(key))
		if err != nil {
			return fmt.Errorf("count %s: %w", key, err)
		}
		if used <= before[key] {
			continue
		}
		if err := fits(ctx, q, tenantID, now, key, used); err != nil {
			return err
		}
	}
	return nil
}

// Room tells whether so many more would fit, without holding the places.
func Room(ctx context.Context, q *db.Queries, tenantID uuid.UUID, now time.Time, key Key, more int) error {
	used, err := q.GetUsage(ctx, string(key))
	if err != nil {
		return fmt.Errorf("count %s: %w", key, err)
	}
	return fits(ctx, q, tenantID, now, key, used+int64(more))
}

func fits(ctx context.Context, q *db.Queries, tenantID uuid.UUID, now time.Time, key Key, used int64) error {
	p, err := Load(ctx, q, tenantID, now)
	if err != nil {
		return err
	}
	if p.State == Ended {
		return ErrEnded
	}
	if limit, limited := p.Limit(key); limited && used > limit {
		return apperr.Conflict("PLAN_LIMIT_REACHED", fmt.Sprintf("Your plan includes %d %s. Deactivate some that are no longer needed, or ask for a larger plan.", limit, words(key, limit)))
	}
	return nil
}

func words(key Key, n int64) string {
	one, many := map[Key]string{Employees: "active employee", Locations: "active location", Gates: "active gate", Operators: "person at desks and gates"}[key], ""
	if many = one + "s"; key == Operators {
		many = "people at desks and gates"
	}
	if n == 1 {
		return one
	}
	return many
}

// value reads a limit as a number, a feature as true or false, and null as no limit.
type value struct{ n *int64 }

func (v *value) UnmarshalJSON(data []byte) error {
	var n int64
	switch string(data) {
	case "null":
		return nil
	case "true":
		n = 1
	case "false":
	default:
		if err := json.Unmarshal(data, &n); err != nil || n < 0 {
			return errors.New("use a whole number, true, false or null")
		}
	}
	v.n = &n
	return nil
}

func decode(data []byte) (map[Key]*int64, error) {
	raw := map[Key]value{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("read entitlements: %w", err)
	}
	values := map[Key]*int64{}
	for key, v := range raw {
		values[key] = v.n
	}
	return values, nil
}

// check finds names that mean nothing and, in a plan, names that are missing.
func check(values map[Key]*int64, complete bool) error {
	known := append(slices.Clone(limits), features...)
	var problems []error
	for key, v := range values {
		switch {
		case !slices.Contains(known, key):
			problems = append(problems, fmt.Errorf("%q is not something that a plan can include", key))
		case slices.Contains(features, key) && (v == nil || *v > 1):
			problems = append(problems, fmt.Errorf("%s must be true or false", key))
		}
	}
	for _, key := range known {
		if _, named := values[key]; !named && complete {
			problems = append(problems, fmt.Errorf("%s is missing", key))
		}
	}
	slices.SortFunc(problems, func(a, b error) int { return cmp.Compare(a.Error(), b.Error()) })
	return errors.Join(problems...)
}
