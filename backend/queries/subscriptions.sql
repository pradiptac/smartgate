-- name: GetSubscription :one
-- The one that runs, or else the last one that ran.
SELECT s.id, s.status, s.current_period_start, s.current_period_end, s.grace_until, p.code, p.name, p.entitlements
FROM subscriptions s JOIN subscription_plans p ON p.id = s.plan_id
WHERE s.tenant_id = @tenant_id
ORDER BY (s.status <> 'cancelled') DESC, s.current_period_end DESC, s.id
LIMIT 1;

-- name: ListEntitlementOverrides :many
SELECT entitlement_key, limit_value FROM subscription_entitlements
WHERE tenant_id = @tenant_id AND subscription_id = @subscription_id;

-- name: LockUsage :exec
SELECT pg_advisory_xact_lock(hashtextextended('usage:' || (@tenant_id::uuid)::text, 0));

-- name: GetUsage :one
SELECT used FROM tenant_usage WHERE key = @key::text;

-- name: ListUsage :many
SELECT key, used FROM tenant_usage;

-- name: CountVisitor :exec
INSERT INTO usage_counters (tenant_id, metric, period_start, value)
SELECT t.id, 'monthly_visitors', date_trunc('month', @at::timestamptz AT TIME ZONE t.timezone)::date, 1
FROM tenants t WHERE t.id = @tenant_id
ON CONFLICT (tenant_id, metric, period_start) DO UPDATE SET value = usage_counters.value + 1, updated_at = now();

-- name: ListVisitorMonths :many
-- This month first, even if nobody came yet, and the eleven before it that had visitors.
SELECT m.month::date AS month, coalesce(c.value, 0)::bigint AS visitors
FROM tenants t
CROSS JOIN LATERAL generate_series(0, 11) AS back
CROSS JOIN LATERAL (SELECT (date_trunc('month', @now::timestamptz AT TIME ZONE t.timezone) - make_interval(months => back))::date AS month) m
LEFT JOIN usage_counters c ON c.tenant_id = t.id AND c.metric = 'monthly_visitors' AND c.period_start = m.month
WHERE t.id = @tenant_id AND (back = 0 OR c.value IS NOT NULL)
ORDER BY m.month DESC;

-- name: SavePlan :exec
INSERT INTO subscription_plans (code, name, monthly_price, currency, entitlements, is_active)
VALUES (@code, @name, (@monthly_price::text)::numeric, @currency, @entitlements, @is_active)
ON CONFLICT (code) DO UPDATE SET name = excluded.name, monthly_price = excluded.monthly_price, currency = excluded.currency,
    entitlements = excluded.entitlements, is_active = excluded.is_active;

-- name: GetPlanID :one
SELECT id FROM subscription_plans WHERE code = @code AND is_active;

-- name: FindTenant :one
SELECT id, name FROM tenants WHERE slug = @slug;

-- name: ListTenants :many
SELECT id, slug, name FROM tenants ORDER BY slug;

-- name: InsertSubscription :one
INSERT INTO subscriptions (tenant_id, plan_id, status, current_period_start, current_period_end, grace_until)
VALUES (@tenant_id, @plan_id, @status, @starts, @ends, @grace_until) RETURNING id;

-- name: UpdateSubscription :exec
UPDATE subscriptions SET plan_id = @plan_id, status = @status, current_period_start = @starts, current_period_end = @ends, grace_until = @grace_until
WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetEntitlementOverride :exec
INSERT INTO subscription_entitlements (tenant_id, subscription_id, entitlement_key, limit_value)
VALUES (@tenant_id, @subscription_id, @entitlement_key, @limit_value)
ON CONFLICT (tenant_id, subscription_id, entitlement_key) DO UPDATE SET limit_value = excluded.limit_value;
