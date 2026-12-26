package entitlement

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
)

// Definition is a plan as it is sold.
type Definition struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// MonthlyPrice is a decimal in text. It is a record for invoices; nothing charges it yet.
	MonthlyPrice string          `json:"monthly_price"`
	Currency     string          `json:"currency"`
	Retired      bool            `json:"retired"`
	Entitlements json.RawMessage `json:"entitlements"`
}

var (
	codePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,40}$`)
	pricePattern = regexp.MustCompile(`^\d{1,10}(\.\d{1,2})?$`)
	coin         = regexp.MustCompile(`^[A-Z]{3}$`)
)

// ReadPlans reads a file of plans and reports everything that is wrong with it.
func ReadPlans(file io.Reader) ([]Definition, error) {
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var plans []Definition
	if err := decoder.Decode(&plans); err != nil {
		return nil, fmt.Errorf("read plans: %w", err)
	}
	var problems []error
	seen := map[string]bool{}
	for _, p := range plans {
		for text, ok := range map[string]bool{
			"code must have small letters, digits and hyphens": codePattern.MatchString(p.Code),
			"code appears twice":                       !seen[p.Code],
			"name is missing":                          strings.TrimSpace(p.Name) != "",
			"monthly_price must look like 1499.00":     pricePattern.MatchString(p.MonthlyPrice),
			"currency must have three capital letters": coin.MatchString(p.Currency),
		} {
			if !ok {
				problems = append(problems, fmt.Errorf("plan %q: %s", p.Code, text))
			}
		}
		seen[p.Code] = true
		values, err := decode(p.Entitlements)
		if err == nil {
			err = check(values, true)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("plan %q: %w", p.Code, err))
		}
	}
	return plans, errors.Join(problems...)
}

// SavePlans adds plans, or changes those with the same code for everybody who has them.
func SavePlans(ctx context.Context, d *database.DB, actor string, plans []Definition) error {
	return d.AcrossTenants(ctx, func(q *db.Queries) error {
		for _, p := range plans {
			var compact bytes.Buffer
			if err := json.Compact(&compact, p.Entitlements); err != nil {
				return fmt.Errorf("plan %s: %w", p.Code, err)
			}
			if err := q.SavePlan(ctx, db.SavePlanParams{
				Code: p.Code, Name: p.Name, MonthlyPrice: p.MonthlyPrice, Currency: p.Currency, Entitlements: compact.Bytes(), IsActive: !p.Retired,
			}); err != nil {
				return fmt.Errorf("save plan %s: %w", p.Code, err)
			}
			if err := log(ctx, q, actor, "plan.saved", nil, p); err != nil {
				return err
			}
		}
		return nil
	})
}

// Change sets the subscription of a tenant.
type Change struct {
	Actor string
	Slug  string
	// Plan is needed for the first subscription. Afterwards empty means the same.
	Plan string
	// Status is trialing, active, past_due, suspended or cancelled.
	Status string
	// Until is the end of the paid time, and GraceDays how long nothing changes after it.
	Until     time.Time
	GraceDays int
	// Exceptions are what this customer has that the plan does not say, such as max_gates=12.
	Exceptions []string
}

var statuses = []string{"trialing", "active", "past_due", "suspended", "cancelled"}

// Subscribe starts or changes a subscription. It deletes nothing, whatever the change.
func Subscribe(ctx context.Context, d *database.DB, c Change, now time.Time) error {
	tenant, err := find(ctx, d, c.Slug)
	if err != nil {
		return err
	}
	return d.InTenant(ctx, tenant.ID, func(q *db.Queries) error { return Start(ctx, q, tenant.ID, c, now) })
}

// Start is Subscribe in the caller's transaction.
func Start(ctx context.Context, q *db.Queries, tenantID uuid.UUID, c Change, now time.Time) error {
	exceptions, err := readExceptions(c.Exceptions)
	if err != nil {
		return err
	}
	if !slices.Contains(statuses, c.Status) {
		return fmt.Errorf("status must be one of %s", strings.Join(statuses, ", "))
	}
	if c.GraceDays < 0 || c.GraceDays > 365 {
		return errors.New("the days of grace must be from 0 to 365")
	}
	if err := q.LockUsage(ctx, tenantID); err != nil {
		return fmt.Errorf("lock subscription: %w", err)
	}
	current, err := q.GetSubscription(ctx, tenantID)
	running := err == nil && current.Status != "cancelled"
	if err != nil && !database.IsNotFound(err) {
		return fmt.Errorf("find subscription: %w", err)
	}
	starts, until, plan := now, c.Until, c.Plan
	if running {
		starts = current.CurrentPeriodStart
		if plan == "" {
			plan = current.Code
		}
		if until.IsZero() {
			until = current.CurrentPeriodEnd
		}
	}
	if plan == "" || until.IsZero() {
		return errors.New("a new subscription needs a plan and an end")
	}
	if !until.After(starts) {
		return errors.New("the end must be after the start")
	}
	planID, err := q.GetPlanID(ctx, plan)
	if database.IsNotFound(err) {
		return fmt.Errorf("there is no plan %q; add it with: provision plans FILE", plan)
	}
	if err != nil {
		return fmt.Errorf("find plan: %w", err)
	}
	grace := until.AddDate(0, 0, c.GraceDays)
	id := current.ID
	if running {
		err = q.UpdateSubscription(ctx, db.UpdateSubscriptionParams{TenantID: tenantID, ID: id, PlanID: planID, Status: c.Status, Starts: starts, Ends: until, GraceUntil: &grace})
	} else {
		id, err = q.InsertSubscription(ctx, db.InsertSubscriptionParams{TenantID: tenantID, PlanID: planID, Status: c.Status, Starts: starts, Ends: until, GraceUntil: &grace})
	}
	if err != nil {
		return fmt.Errorf("save subscription: %w", err)
	}
	for key, limit := range exceptions {
		if err := q.SetEntitlementOverride(ctx, db.SetEntitlementOverrideParams{TenantID: tenantID, SubscriptionID: id, EntitlementKey: string(key), LimitValue: limit}); err != nil {
			return fmt.Errorf("save exception: %w", err)
		}
	}
	return log(ctx, q, c.Actor, "subscription.saved", &tenantID, map[string]any{
		"plan": plan, "status": c.Status, "until": until, "grace_until": grace, "exceptions": c.Exceptions,
	})
}

func readExceptions(texts []string) (map[Key]*int64, error) {
	values := map[Key]*int64{}
	for _, text := range texts {
		key, limit, ok := strings.Cut(text, "=")
		if !ok {
			return nil, fmt.Errorf("%q must look like max_gates=12 or max_gates=unlimited", text)
		}
		var v value
		if limit != "unlimited" {
			if err := v.UnmarshalJSON([]byte(limit)); err != nil || limit == "null" {
				return nil, fmt.Errorf("%s: use a whole number, true, false or unlimited", key)
			}
		}
		values[Key(key)] = v.n
	}
	return values, check(values, false)
}

func find(ctx context.Context, d *database.DB, slug string) (t db.FindTenantRow, err error) {
	err = d.AcrossTenants(ctx, func(q *db.Queries) error {
		t, err = q.FindTenant(ctx, slug)
		return err
	})
	if database.IsNotFound(err) {
		return t, fmt.Errorf("there is no tenant %q", slug)
	}
	return t, err
}

func log(ctx context.Context, q *db.Queries, actor, action string, tenantID *uuid.UUID, details any) error {
	data, err := json.Marshal(details)
	if err != nil {
		return err
	}
	if err := q.InsertPlatformAuditLog(ctx, db.InsertPlatformAuditLogParams{Actor: actor, Action: action, AffectedTenant: tenantID, Details: data}); err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	return nil
}

// WriteUsage writes one line for each tenant, for whoever writes the bills. It holds numbers
// and no personal data.
func WriteUsage(ctx context.Context, d *database.DB, out io.Writer, now time.Time) error {
	var tenants []db.ListTenantsRow
	if err := d.AcrossTenants(ctx, func(q *db.Queries) (err error) {
		tenants, err = q.ListTenants(ctx)
		return err
	}); err != nil {
		return fmt.Errorf("list tenants: %w", err)
	}
	header := []string{"organization", "plan", "state", "last_day"}
	for _, key := range limits {
		header = append(header, string(key))
	}
	if _, err := fmt.Fprintln(out, strings.Join(append(header, "visitors_last_month"), "\t")); err != nil {
		return err
	}
	for _, t := range tenants {
		var o Overview
		if err := d.InTenant(ctx, t.ID, func(q *db.Queries) (err error) {
			o, err = Describe(ctx, q, t.ID, now)
			return err
		}); err != nil {
			return fmt.Errorf("%s: %w", t.Slug, err)
		}
		line := []string{t.Slug, "-", string(o.State), "-"}
		if o.Plan != nil {
			line[1], line[3] = *o.Plan, o.EndsAt.Add(-time.Second).Format(time.DateOnly)
		}
		for _, l := range o.Limits {
			used, included := strconv.FormatInt(l.Used, 10), ""
			if l.Included != nil {
				included = "/" + strconv.FormatInt(*l.Included, 10)
			}
			if l.Key == StorageGB {
				used = strconv.FormatFloat(float64(l.Used)/gigabyte, 'f', 2, 64)
				if l.Included != nil {
					included = "/" + strconv.FormatInt(*l.Included/gigabyte, 10)
				}
			}
			line = append(line, used+included)
		}
		// Bills are written when a month is over. A month without visitors is not in the list.
		last := "0"
		if this, err := time.Parse("2006-01", o.Months[0].Month); err == nil && len(o.Months) > 1 && o.Months[1].Month == this.AddDate(0, -1, 0).Format("2006-01") {
			last = strconv.FormatInt(o.Months[1].Visitors, 10)
		}
		if _, err := fmt.Fprintln(out, strings.Join(append(line, last), "\t")); err != nil {
			return err
		}
	}
	return nil
}
