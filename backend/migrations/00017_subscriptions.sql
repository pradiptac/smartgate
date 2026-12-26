-- +goose Up
INSERT INTO permissions (key, description) VALUES
    ('tenant.export', 'Take out a copy of all records');
INSERT INTO role_permissions (tenant_id, role_id, permission_key)
SELECT tenant_id, id, 'tenant.export' FROM roles WHERE is_system AND key = 'tenant_admin';

ALTER TABLE visitor_photos ADD COLUMN file_size_bytes BIGINT NOT NULL DEFAULT 0 CHECK (file_size_bytes >= 0);

-- What the current tenant uses of what a plan limits. The view reads with the rights of its
-- owner, so that the platform role learns these numbers and nothing else about people.
CREATE VIEW tenant_usage AS
SELECT 'max_employees'::text AS key, count(*)::bigint AS used FROM employees
WHERE tenant_id = app.current_tenant_id() AND status = 'active'
UNION ALL
SELECT 'max_locations'::text, count(*)::bigint FROM locations
WHERE tenant_id = app.current_tenant_id() AND status = 'active'
UNION ALL
SELECT 'max_gates'::text, count(*)::bigint FROM gates
WHERE tenant_id = app.current_tenant_id() AND is_active
UNION ALL
-- Everybody who can sign in and scan passes or register visitors.
SELECT 'max_operators'::text, count(DISTINCT u.id)::bigint FROM users u
JOIN user_roles ur ON ur.tenant_id = u.tenant_id AND ur.user_id = u.id
JOIN role_permissions rp ON rp.tenant_id = ur.tenant_id AND rp.role_id = ur.role_id
     AND rp.permission_key IN ('gate.scan', 'visitor.create')
LEFT JOIN employees e ON e.tenant_id = u.tenant_id AND e.id = u.employee_id
WHERE u.tenant_id = app.current_tenant_id() AND u.status <> 'suspended' AND coalesce(e.status = 'active', true)
UNION ALL
-- In bytes. The limit is in gigabytes.
SELECT 'storage_gb'::text, (
    coalesce((SELECT sum(file_size_bytes) FROM visitor_documents
              WHERE tenant_id = app.current_tenant_id() AND uploaded_at IS NOT NULL AND deleted_at IS NULL), 0)
    + coalesce((SELECT sum(file_size_bytes) FROM visitor_photos WHERE tenant_id = app.current_tenant_id()), 0))::bigint;
GRANT SELECT ON tenant_usage TO gatepass_app, gatepass_platform;

-- How many people came in, by month at the tenant. The count stays when old visits are deleted.
INSERT INTO usage_counters (tenant_id, metric, period_start, value)
SELECT v.tenant_id, 'monthly_visitors', date_trunc('month', v.checked_in_at AT TIME ZONE t.timezone)::date, count(*)
FROM visit_sessions v JOIN tenants t ON t.id = v.tenant_id GROUP BY 1, 2, 3
ON CONFLICT (tenant_id, metric, period_start) DO UPDATE SET value = excluded.value;

-- Copies of all records that a customer asked for. The file is deleted after some days.
CREATE TABLE data_exports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    requested_by UUID NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready', 'failed', 'deleted')),
    object_key TEXT NOT NULL,
    file_size_bytes BIGINT CHECK (file_size_bytes > 0),
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (object_key LIKE 'tenant/' || tenant_id::text || '/%'),
    CHECK (status <> 'ready' OR (file_size_bytes IS NOT NULL AND expires_at IS NOT NULL)),
    FOREIGN KEY (tenant_id, requested_by) REFERENCES users (tenant_id, id)
);
CREATE UNIQUE INDEX one_pending_export_per_tenant ON data_exports (tenant_id) WHERE status = 'pending';
CREATE INDEX data_exports_recent_idx ON data_exports (tenant_id, created_at DESC);
CALL app.protect_tenant_table('data_exports');

-- +goose Down
DROP TABLE data_exports;
DROP VIEW tenant_usage;
ALTER TABLE visitor_photos DROP COLUMN file_size_bytes;
DELETE FROM role_permissions WHERE permission_key = 'tenant.export';
DELETE FROM permissions WHERE key = 'tenant.export';
