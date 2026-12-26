-- +goose Up
INSERT INTO permissions (key, description) VALUES
    ('emergency.alert', 'Tell everybody at a location about an emergency');
INSERT INTO role_permissions (tenant_id, role_id, permission_key)
SELECT tenant_id, id, 'emergency.alert' FROM roles WHERE is_system AND key IN ('tenant_admin', 'security_supervisor');

-- Everybody who holds a permission at a location and can sign in.
-- +goose StatementBegin
CREATE FUNCTION app.users_who(p_tenant UUID, p_permission TEXT, p_location UUID) RETURNS SETOF UUID
LANGUAGE sql STABLE
AS $$
    SELECT DISTINCT u.id FROM users u
    JOIN user_roles ur ON ur.tenant_id = u.tenant_id AND ur.user_id = u.id
    JOIN role_permissions rp ON rp.tenant_id = ur.tenant_id AND rp.role_id = ur.role_id AND rp.permission_key = p_permission
    JOIN locations l ON l.tenant_id = u.tenant_id AND l.id = p_location
    LEFT JOIN employees e ON e.tenant_id = u.tenant_id AND e.id = u.employee_id
    WHERE u.tenant_id = p_tenant AND u.status = 'active' AND coalesce(e.status = 'active', true)
      AND (ur.scope_mode = 'tenant' OR EXISTS (
            SELECT 1 FROM role_scopes rs LEFT JOIN gates g ON g.tenant_id = rs.tenant_id AND g.id = rs.gate_id
            WHERE rs.tenant_id = ur.tenant_id AND rs.user_role_id = ur.id
              AND (rs.location_id = l.id OR rs.company_id = l.company_id OR g.location_id = l.id)))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION app.users_who(UUID, TEXT, UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.users_who(UUID, TEXT, UUID) TO gatepass_app, gatepass_worker;

-- What was said in an emergency, by whom and to how many. Nobody can change it afterwards.
CREATE TABLE emergency_alerts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    location_id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('emergency', 'all_clear')),
    message TEXT NOT NULL CHECK (length(message) BETWEEN 1 AND 300),
    sent_by UUID NOT NULL,
    idempotency_key TEXT NOT NULL CHECK (length(idempotency_key) BETWEEN 8 AND 200),
    staff INTEGER NOT NULL CHECK (staff >= 0),
    visitors INTEGER NOT NULL CHECK (visitors >= 0),
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (tenant_id, id),
    CONSTRAINT emergency_alerts_key UNIQUE (tenant_id, sent_by, idempotency_key),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id),
    FOREIGN KEY (tenant_id, sent_by) REFERENCES users (tenant_id, id)
);
CREATE INDEX emergency_alerts_location_idx ON emergency_alerts (tenant_id, location_id, created_at DESC);
CALL app.protect_tenant_table('emergency_alerts', 'SELECT, INSERT');

-- The list of messages that administrators see.
CREATE INDEX outbox_events_log_idx ON outbox_events (tenant_id, created_at DESC, id DESC);

-- +goose Down
DROP INDEX outbox_events_log_idx;
DROP TABLE emergency_alerts;
DROP FUNCTION app.users_who(UUID, TEXT, UUID);
DELETE FROM role_permissions WHERE permission_key = 'emergency.alert';
DELETE FROM permissions WHERE key = 'emergency.alert';
