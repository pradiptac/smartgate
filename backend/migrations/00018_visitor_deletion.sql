-- +goose Up
INSERT INTO permissions (key, description) VALUES ('visitor.delete', 'Delete the details of a visitor');
INSERT INTO role_permissions (tenant_id, role_id, permission_key)
SELECT tenant_id, id, 'visitor.delete' FROM roles WHERE is_system AND key = 'tenant_admin';

COMMENT ON COLUMN visitors.status IS 'archived: name, contacts and photograph were deleted. Past visits still refer to the row.';

-- Why the details of a visitor are still needed at a moment, or nothing.
CREATE FUNCTION app.visitor_needed_for(p_tenant UUID, p_visitor UUID, p_at TIMESTAMPTZ) RETURNS TEXT
LANGUAGE sql STABLE
AS $$
    SELECT CASE
        WHEN EXISTS (SELECT 1 FROM booking_visitors bv
                     JOIN visit_sessions s ON s.tenant_id = bv.tenant_id AND s.booking_visitor_id = bv.id
                     WHERE bv.tenant_id = p_tenant AND bv.visitor_id = p_visitor AND s.status = 'inside') THEN 'inside'
        WHEN EXISTS (SELECT 1 FROM booking_visitors bv
                     JOIN visitor_bookings b ON b.tenant_id = bv.tenant_id AND b.id = bv.booking_id
                     WHERE bv.tenant_id = p_tenant AND bv.visitor_id = p_visitor
                       AND b.status IN ('pending_approval', 'approved') AND b.scheduled_end > p_at) THEN 'expected'
        WHEN app.visitor_restriction(p_tenant, p_visitor, p_at) IS NOT NULL THEN 'restricted'
    END
$$;
REVOKE ALL ON FUNCTION app.visitor_needed_for(UUID, UUID, TIMESTAMPTZ) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.visitor_needed_for(UUID, UUID, TIMESTAMPTZ) TO gatepass_app, gatepass_worker;

-- The tenants whose old records nobody has looked for since a moment. The worker learns
-- their IDs and nothing else, and then works inside one tenant at a time.
CREATE FUNCTION app.tenants_to_clean(p_since TIMESTAMPTZ) RETURNS SETOF UUID
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT t.id FROM public.tenants t
    WHERE NOT EXISTS (SELECT 1 FROM public.data_retention_jobs j
                      WHERE j.tenant_id = t.id AND j.data_class = 'visitors' AND j.status <> 'failed' AND j.started_at > p_since)
    ORDER BY t.id
$$;
REVOKE ALL ON FUNCTION app.tenants_to_clean(TIMESTAMPTZ) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.tenants_to_clean(TIMESTAMPTZ) TO gatepass_worker;

-- A code that was sent to a contact is worth nothing after a while, and its hash can still
-- be matched to a number. A file that was never used no longer needs to know its sender.
ALTER TABLE visitor_documents DROP CONSTRAINT document_has_an_owner,
    ADD CONSTRAINT document_has_an_owner CHECK (visitor_id IS NOT NULL OR contact_challenge_id IS NOT NULL OR deleted_at IS NOT NULL);
GRANT DELETE ON contact_challenges TO gatepass_worker;

-- The messages in an inbox name visitors.
GRANT DELETE ON notifications TO gatepass_app, gatepass_worker;
ALTER TABLE data_retention_jobs DROP CONSTRAINT data_retention_jobs_data_class_check,
    ADD CONSTRAINT data_retention_jobs_data_class_check
        CHECK (data_class IN ('documents', 'photos', 'visitors', 'challenges', 'exports', 'notifications'));
CREATE INDEX contact_challenges_age_idx ON contact_challenges (tenant_id, created_at);

-- +goose Down
DROP INDEX contact_challenges_age_idx;
DELETE FROM data_retention_jobs WHERE data_class = 'notifications';
ALTER TABLE data_retention_jobs DROP CONSTRAINT data_retention_jobs_data_class_check,
    ADD CONSTRAINT data_retention_jobs_data_class_check
        CHECK (data_class IN ('documents', 'photos', 'visitors', 'challenges', 'exports'));
REVOKE DELETE ON notifications FROM gatepass_app, gatepass_worker;
REVOKE DELETE ON contact_challenges FROM gatepass_worker;
DROP FUNCTION app.tenants_to_clean(TIMESTAMPTZ);
DROP FUNCTION app.visitor_needed_for(UUID, UUID, TIMESTAMPTZ);
COMMENT ON COLUMN visitors.status IS NULL;
DELETE FROM role_permissions WHERE permission_key = 'visitor.delete';
DELETE FROM permissions WHERE key = 'visitor.delete';
