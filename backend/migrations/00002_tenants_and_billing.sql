-- +goose Up
CREATE TABLE platform_users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL,
    display_name TEXT NOT NULL,
    password_hash TEXT,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX platform_users_email_idx ON platform_users (lower(email));

CREATE TABLE resellers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id UUID REFERENCES resellers (id),
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (parent_id <> id)
);

CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reseller_id UUID REFERENCES resellers (id),
    slug TEXT NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{1,61}[a-z0-9])$'),
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('provisioning', 'active', 'suspended', 'closed')),
    deployment_mode TEXT NOT NULL DEFAULT 'saas' CHECK (deployment_mode IN ('saas', 'dedicated')),
    timezone TEXT NOT NULL DEFAULT 'Asia/Kolkata',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- tenants is keyed by id and not tenant_id, so it cannot use protect_tenant_table.
ALTER TABLE tenants ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_tenant ON tenants FOR SELECT USING (id = (SELECT app.current_tenant_id()));
CREATE POLICY platform_all ON tenants TO gatepass_platform USING (true) WITH CHECK (true);
GRANT SELECT ON tenants TO gatepass_app, gatepass_worker;
CREATE TRIGGER set_updated_at BEFORE UPDATE ON tenants
    FOR EACH ROW EXECUTE FUNCTION app.set_updated_at();

-- Login and visitor pages know only the slug. This is the one tenant lookup that runs
-- without a tenant context, and it returns nothing private.
CREATE FUNCTION app.resolve_tenant(p_slug TEXT)
RETURNS TABLE (id UUID, name TEXT, status TEXT, timezone TEXT)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$ SELECT t.id, t.name, t.status, t.timezone FROM public.tenants t WHERE t.slug = p_slug $$;
REVOKE ALL ON FUNCTION app.resolve_tenant(TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.resolve_tenant(TEXT) TO gatepass_app;

CREATE TABLE tenant_settings (
    tenant_id UUID PRIMARY KEY REFERENCES tenants (id),
    logo_object_key TEXT,
    brand_color TEXT CHECK (brand_color ~ '^#[0-9a-fA-F]{6}$'),
    privacy_notice TEXT,
    privacy_notice_version INTEGER NOT NULL DEFAULT 1,
    reception_contact_required BOOLEAN NOT NULL DEFAULT true,
    public_booking_enabled BOOLEAN NOT NULL DEFAULT true,
    approval_expiry_minutes INTEGER NOT NULL DEFAULT 1440 CHECK (approval_expiry_minutes > 0),
    approval_fallback_role_key TEXT NOT NULL DEFAULT 'tenant_admin',
    pass_early_entry_minutes INTEGER NOT NULL DEFAULT 30 CHECK (pass_early_entry_minutes BETWEEN 0 AND 1440),
    pass_grace_minutes INTEGER NOT NULL DEFAULT 30 CHECK (pass_grace_minutes BETWEEN 0 AND 1440),
    delayed_checkout_minutes INTEGER NOT NULL DEFAULT 60 CHECK (delayed_checkout_minutes >= 0),
    document_retention_days INTEGER NOT NULL DEFAULT 90 CHECK (document_retention_days > 0),
    visitor_retention_days INTEGER NOT NULL DEFAULT 365 CHECK (visitor_retention_days > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CALL app.protect_tenant_table('tenant_settings');

CREATE TABLE tenant_domains (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    domain TEXT NOT NULL CHECK (domain = lower(domain)),
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (domain)
);
CALL app.protect_tenant_table('tenant_domains', 'SELECT');

CREATE TABLE subscription_plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    monthly_price NUMERIC(12, 2) NOT NULL CHECK (monthly_price >= 0),
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    entitlements JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
GRANT SELECT ON subscription_plans TO gatepass_app, gatepass_worker;

CREATE TABLE subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    plan_id UUID NOT NULL REFERENCES subscription_plans (id),
    status TEXT NOT NULL CHECK (status IN ('trialing', 'active', 'past_due', 'suspended', 'cancelled')),
    current_period_start TIMESTAMPTZ NOT NULL,
    current_period_end TIMESTAMPTZ NOT NULL,
    grace_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (current_period_end > current_period_start)
);
CREATE UNIQUE INDEX one_live_subscription_per_tenant ON subscriptions (tenant_id) WHERE status <> 'cancelled';
CALL app.protect_tenant_table('subscriptions', 'SELECT');

-- Overrides of the plan for one tenant. NULL means unlimited.
CREATE TABLE subscription_entitlements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    subscription_id UUID NOT NULL,
    entitlement_key TEXT NOT NULL,
    limit_value BIGINT CHECK (limit_value >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, subscription_id, entitlement_key),
    FOREIGN KEY (tenant_id, subscription_id) REFERENCES subscriptions (tenant_id, id)
);
CALL app.protect_tenant_table('subscription_entitlements', 'SELECT');

CREATE TABLE usage_counters (
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    metric TEXT NOT NULL,
    period_start DATE NOT NULL,
    value BIGINT NOT NULL DEFAULT 0 CHECK (value >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, metric, period_start)
);
CALL app.protect_tenant_table('usage_counters');

CREATE TABLE billing_customers (
    tenant_id UUID PRIMARY KEY REFERENCES tenants (id),
    provider TEXT NOT NULL,
    provider_customer_id TEXT NOT NULL,
    billing_email TEXT,
    tax_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_customer_id)
);
CALL app.protect_tenant_table('billing_customers', 'SELECT');

CREATE TABLE billing_invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    subscription_id UUID NOT NULL,
    invoice_number TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL CHECK (status IN ('draft', 'open', 'paid', 'void', 'uncollectible')),
    subtotal NUMERIC(12, 2) NOT NULL CHECK (subtotal >= 0),
    tax NUMERIC(12, 2) NOT NULL DEFAULT 0 CHECK (tax >= 0),
    total NUMERIC(12, 2) GENERATED ALWAYS AS (subtotal + tax) STORED,
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    issued_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ,
    paid_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, subscription_id) REFERENCES subscriptions (tenant_id, id)
);
CREATE INDEX billing_invoices_tenant_idx ON billing_invoices (tenant_id, created_at DESC);
CALL app.protect_tenant_table('billing_invoices', 'SELECT');

-- The platform role administers tenants and billing across tenants.
GRANT SELECT, INSERT, UPDATE ON
    platform_users, resellers, tenants, tenant_settings, subscription_plans, subscriptions,
    subscription_entitlements, usage_counters, billing_customers, billing_invoices
    TO gatepass_platform;
GRANT SELECT, INSERT, UPDATE, DELETE ON tenant_domains TO gatepass_platform;
CREATE POLICY platform_all ON tenant_settings TO gatepass_platform USING (true) WITH CHECK (true);
CREATE POLICY platform_all ON tenant_domains TO gatepass_platform USING (true) WITH CHECK (true);
CREATE POLICY platform_all ON subscriptions TO gatepass_platform USING (true) WITH CHECK (true);
CREATE POLICY platform_all ON subscription_entitlements TO gatepass_platform USING (true) WITH CHECK (true);
CREATE POLICY platform_all ON usage_counters TO gatepass_platform USING (true) WITH CHECK (true);
CREATE POLICY platform_all ON billing_customers TO gatepass_platform USING (true) WITH CHECK (true);
CREATE POLICY platform_all ON billing_invoices TO gatepass_platform USING (true) WITH CHECK (true);
CREATE TRIGGER set_updated_at BEFORE UPDATE ON platform_users FOR EACH ROW EXECUTE FUNCTION app.set_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON resellers FOR EACH ROW EXECUTE FUNCTION app.set_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON subscription_plans FOR EACH ROW EXECUTE FUNCTION app.set_updated_at();

-- +goose Down
DROP TABLE billing_invoices, billing_customers, usage_counters, subscription_entitlements,
    subscriptions, subscription_plans, tenant_domains, tenant_settings;
DROP FUNCTION app.resolve_tenant(TEXT);
DROP TABLE tenants, resellers, platform_users;
