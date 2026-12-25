-- +goose Up
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    actor_user_id UUID,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('user', 'visitor', 'system', 'support')),
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id UUID,
    request_id TEXT,
    ip_address INET,
    user_agent TEXT,
    before_data JSONB,
    after_data JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (actor_type <> 'user' OR actor_user_id IS NOT NULL),
    FOREIGN KEY (tenant_id, actor_user_id) REFERENCES users (tenant_id, id)
);
CREATE INDEX audit_logs_time_idx ON audit_logs (tenant_id, created_at DESC, id DESC);
CREATE INDEX audit_logs_resource_idx ON audit_logs (tenant_id, resource_type, resource_id, created_at DESC);
CREATE INDEX audit_logs_actor_idx ON audit_logs (tenant_id, actor_user_id, created_at DESC);
CALL app.protect_tenant_table('audit_logs', 'SELECT, INSERT');
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION app.reject_change();

-- Actions by platform staff and tooling. The API role has no access.
CREATE TABLE platform_audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor TEXT NOT NULL,
    action TEXT NOT NULL,
    affected_tenant UUID REFERENCES tenants (id),
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX platform_audit_logs_time_idx ON platform_audit_logs (created_at DESC);
GRANT SELECT, INSERT ON platform_audit_logs TO gatepass_platform;
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE ON platform_audit_logs
    FOR EACH ROW EXECUTE FUNCTION app.reject_change();

-- Work to do after commit. See ADR-0005 for secret_ciphertext.
CREATE TABLE outbox_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    secret_ciphertext BYTEA,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'dead')),
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 8 CHECK (max_attempts > 0),
    available_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- An OTP is worthless after it expires, so sending stops then.
    expires_at TIMESTAMPTZ,
    last_error TEXT,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK ((status = 'pending') = (finished_at IS NULL)),
    CHECK (status = 'pending' OR secret_ciphertext IS NULL)
);
CREATE INDEX outbox_events_due_idx ON outbox_events (available_at) WHERE status = 'pending';
CREATE INDEX outbox_events_dead_idx ON outbox_events (tenant_id, finished_at) WHERE status = 'dead';
CALL app.protect_tenant_table('outbox_events');
-- The worker is the only role that reads across tenants, and only in this table.
CREATE POLICY worker_all ON outbox_events TO gatepass_worker USING (true) WITH CHECK (true);

CREATE TABLE notification_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    event_type TEXT NOT NULL,
    channel TEXT NOT NULL CHECK (channel IN ('email', 'sms', 'push', 'whatsapp', 'in_app')),
    locale TEXT NOT NULL DEFAULT 'en',
    subject TEXT,
    body TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, event_type, channel, locale)
);
CALL app.protect_tenant_table('notification_templates');

-- In-app inbox of a user.
CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    user_id UUID NOT NULL,
    event_type TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    resource_type TEXT,
    resource_id UUID,
    read_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id)
);
CREATE INDEX notifications_user_idx ON notifications (tenant_id, user_id, created_at DESC);
CALL app.protect_tenant_table('notifications');

CREATE TABLE notification_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    outbox_event_id UUID NOT NULL,
    channel TEXT NOT NULL CHECK (channel IN ('email', 'sms', 'push', 'whatsapp', 'in_app')),
    provider TEXT NOT NULL,
    attempt INTEGER NOT NULL CHECK (attempt > 0),
    status TEXT NOT NULL CHECK (status IN ('sent', 'failed')),
    provider_message_id TEXT,
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, outbox_event_id, channel, attempt),
    FOREIGN KEY (tenant_id, outbox_event_id) REFERENCES outbox_events (tenant_id, id)
);
CALL app.protect_tenant_table('notification_deliveries', 'SELECT, INSERT');

CREATE TABLE push_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    user_id UUID NOT NULL,
    session_id UUID NOT NULL,
    token TEXT NOT NULL UNIQUE,
    platform TEXT NOT NULL CHECK (platform IN ('ios', 'android')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id),
    FOREIGN KEY (tenant_id, session_id) REFERENCES user_sessions (tenant_id, id)
);
CREATE INDEX push_tokens_user_idx ON push_tokens (tenant_id, user_id);
CALL app.protect_tenant_table('push_tokens', 'SELECT, INSERT, UPDATE, DELETE');

CREATE TABLE webhook_endpoints (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    url TEXT NOT NULL CHECK (url LIKE 'https://%'),
    secret_ciphertext BYTEA NOT NULL,
    event_types TEXT[] NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CALL app.protect_tenant_table('webhook_endpoints', 'SELECT, INSERT, UPDATE, DELETE');

CREATE TABLE webhook_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    -- Kept after the endpoint is deleted, so this is not a foreign key.
    endpoint_id UUID NOT NULL,
    outbox_event_id UUID NOT NULL,
    attempt INTEGER NOT NULL CHECK (attempt > 0),
    response_status INTEGER,
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, outbox_event_id) REFERENCES outbox_events (tenant_id, id)
);
CREATE INDEX webhook_deliveries_endpoint_idx ON webhook_deliveries (tenant_id, endpoint_id, created_at DESC);
CALL app.protect_tenant_table('webhook_deliveries', 'SELECT, INSERT');

CREATE TABLE idempotency_keys (
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    actor TEXT NOT NULL,
    key TEXT NOT NULL CHECK (length(key) BETWEEN 8 AND 200),
    operation TEXT NOT NULL,
    request_hash BYTEA NOT NULL,
    resource_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, actor, operation, key)
);
CREATE INDEX idempotency_keys_expiry_idx ON idempotency_keys (expires_at);
CALL app.protect_tenant_table('idempotency_keys', 'SELECT, INSERT, UPDATE, DELETE');

CREATE TABLE consent_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    visitor_id UUID NOT NULL,
    booking_id UUID,
    purpose TEXT NOT NULL,
    notice_version INTEGER NOT NULL,
    given_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    withdrawn_at TIMESTAMPTZ,
    ip_address INET,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES visitors (tenant_id, id),
    FOREIGN KEY (tenant_id, booking_id) REFERENCES visitor_bookings (tenant_id, id)
);
CREATE INDEX consent_records_visitor_idx ON consent_records (tenant_id, visitor_id);
CALL app.protect_tenant_table('consent_records');

CREATE TABLE privacy_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    visitor_id UUID,
    request_type TEXT NOT NULL CHECK (request_type IN ('access', 'correction', 'erasure', 'grievance')),
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_progress', 'completed', 'refused')),
    details TEXT,
    handled_by UUID,
    due_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES visitors (tenant_id, id),
    FOREIGN KEY (tenant_id, handled_by) REFERENCES users (tenant_id, id)
);
CREATE INDEX privacy_requests_open_idx ON privacy_requests (tenant_id, due_at) WHERE status IN ('open', 'in_progress');
CALL app.protect_tenant_table('privacy_requests');

CREATE TABLE data_retention_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    data_class TEXT NOT NULL CHECK (data_class IN ('documents', 'photos', 'visitors', 'challenges', 'exports')),
    cutoff TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    deleted_count BIGINT NOT NULL DEFAULT 0,
    error TEXT,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CREATE INDEX data_retention_jobs_tenant_idx ON data_retention_jobs (tenant_id, created_at DESC);
CALL app.protect_tenant_table('data_retention_jobs');

-- Provisioning queues the first administrator's invitation.
GRANT SELECT, INSERT ON outbox_events TO gatepass_platform;

-- +goose Down
DROP TABLE data_retention_jobs, privacy_requests, consent_records, idempotency_keys,
    webhook_deliveries, webhook_endpoints, push_tokens, notification_deliveries, notifications,
    notification_templates, outbox_events, platform_audit_logs, audit_logs;
