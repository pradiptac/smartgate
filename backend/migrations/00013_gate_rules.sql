-- +goose Up
-- Letting somebody in whose code cannot be scanned needs its own permission.
INSERT INTO permissions (key, description) VALUES
    ('gate.exception.authorize', 'Let somebody in whose code cannot be scanned');
INSERT INTO role_permissions (tenant_id, role_id, permission_key)
SELECT tenant_id, id, 'gate.exception.authorize' FROM roles WHERE is_system AND key IN ('tenant_admin', 'security_supervisor');

-- A contact is stored as a hash, so staff need a hint to recognize the entry by.
ALTER TABLE visitor_restrictions
    ADD COLUMN contact_hint TEXT,
    ADD CHECK ((contact_hmac IS NULL) = (contact_hint IS NULL));
CREATE INDEX visitor_restrictions_list_idx ON visitor_restrictions (tenant_id, created_at DESC, id DESC);

-- What the restriction list says about a visitor at a moment: 'blocked', 'watch' or nothing.
-- An entry with a contact counts for everybody who has given that contact.
-- +goose StatementBegin
CREATE FUNCTION app.visitor_restriction(p_tenant UUID, p_visitor UUID, p_at TIMESTAMPTZ) RETURNS TEXT
LANGUAGE sql STABLE
AS $$
    SELECT r.restriction_type FROM visitor_restrictions r
    WHERE r.tenant_id = p_tenant AND r.lifted_at IS NULL AND r.starts_at <= p_at AND (r.ends_at IS NULL OR r.ends_at > p_at)
      AND (r.visitor_id = p_visitor OR r.contact_hmac IN (
            SELECT c.lookup_hmac FROM visitor_contacts c WHERE c.tenant_id = p_tenant AND c.visitor_id = p_visitor))
    ORDER BY r.restriction_type = 'blocked' DESC LIMIT 1
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION app.visitor_restriction(UUID, UUID, TIMESTAMPTZ) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.visitor_restriction(UUID, UUID, TIMESTAMPTZ) TO gatepass_app, gatepass_worker;

-- Whatever the code does, nobody comes in without a pass that was spent on this entry, an
-- approved visit at this place, a checked identity and a gate that lets people in.
-- +goose StatementBegin
CREATE FUNCTION app.check_entry() RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    v_visitor UUID;
BEGIN
    SELECT bv.visitor_id INTO v_visitor
    FROM visitor_passes p
    JOIN visitor_bookings b ON b.tenant_id = p.tenant_id AND b.id = p.booking_id
    JOIN booking_visitors bv ON bv.tenant_id = p.tenant_id AND bv.id = p.booking_visitor_id
    JOIN gates g ON g.tenant_id = p.tenant_id AND g.id = NEW.checked_in_gate_id
    WHERE p.tenant_id = NEW.tenant_id AND p.id = NEW.pass_id AND p.status = 'consumed'
      AND b.status = 'approved' AND b.location_id = NEW.location_id
      AND bv.identity_review_status IN ('verified', 'not_required')
      AND g.location_id = NEW.location_id AND g.is_active AND g.gate_type IN ('entry', 'both');
    IF NOT FOUND THEN
        RAISE EXCEPTION 'this entry is not allowed' USING ERRCODE = 'check_violation', CONSTRAINT = 'entry_is_allowed';
    END IF;
    IF app.visitor_restriction(NEW.tenant_id, v_visitor, NEW.checked_in_at) = 'blocked' THEN
        RAISE EXCEPTION 'this visitor is blocked' USING ERRCODE = 'check_violation', CONSTRAINT = 'visitor_is_not_blocked';
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
-- After the insert, so that row-level security and the unique indexes answer first.
CREATE TRIGGER check_entry AFTER INSERT ON visit_sessions
    FOR EACH ROW EXECUTE FUNCTION app.check_entry();

-- A visit changes once, when it ends. Who came in, when and where never changes.
-- +goose StatementBegin
CREATE FUNCTION app.check_exit() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.status <> 'inside' THEN
        RAISE EXCEPTION 'this visit has ended' USING ERRCODE = 'check_violation', CONSTRAINT = 'visit_ends_once';
    END IF;
    IF (NEW.tenant_id, NEW.booking_id, NEW.booking_visitor_id, NEW.pass_id, NEW.location_id, NEW.checked_in_at, NEW.checked_in_gate_id)
       IS DISTINCT FROM
       (OLD.tenant_id, OLD.booking_id, OLD.booking_visitor_id, OLD.pass_id, OLD.location_id, OLD.checked_in_at, OLD.checked_in_gate_id) THEN
        RAISE EXCEPTION 'an entry cannot be changed' USING ERRCODE = 'check_violation', CONSTRAINT = 'entry_is_final';
    END IF;
    IF NEW.checked_out_gate_id IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM gates g WHERE g.tenant_id = NEW.tenant_id AND g.id = NEW.checked_out_gate_id AND g.location_id = NEW.location_id
          AND (NEW.status = 'exception_closed' OR g.is_active AND g.gate_type IN ('exit', 'both'))) THEN
        RAISE EXCEPTION 'nobody can leave through this gate' USING ERRCODE = 'check_violation', CONSTRAINT = 'exit_is_allowed';
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER check_exit AFTER UPDATE ON visit_sessions
    FOR EACH ROW EXECUTE FUNCTION app.check_exit();

-- Once somebody has come in, a booking can only be completed, and only when nobody is left.
-- +goose StatementBegin
CREATE FUNCTION app.check_booking_visits() RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    v_came BOOLEAN;
    v_inside BOOLEAN;
BEGIN
    IF (NEW.status, NEW.scheduled_start, NEW.scheduled_end, NEW.location_id)
       IS NOT DISTINCT FROM (OLD.status, OLD.scheduled_start, OLD.scheduled_end, OLD.location_id) THEN
        RETURN NEW;
    END IF;
    SELECT count(*) > 0, count(*) FILTER (WHERE v.status = 'inside') > 0 INTO v_came, v_inside
    FROM visit_sessions v WHERE v.tenant_id = NEW.tenant_id AND v.booking_id = NEW.id;
    IF v_came AND NEW.status <> 'completed' THEN
        RAISE EXCEPTION 'a visit that has started cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'visit_has_not_started';
    END IF;
    IF NEW.status = 'completed' AND (NOT v_came OR v_inside) THEN
        RAISE EXCEPTION 'a booking is complete when everybody who came has left'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'everybody_has_left';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER check_booking_visits BEFORE UPDATE OF status, scheduled_start, scheduled_end, location_id ON visitor_bookings
    FOR EACH ROW EXECUTE FUNCTION app.check_booking_visits();

-- +goose Down
DROP TRIGGER check_booking_visits ON visitor_bookings;
DROP FUNCTION app.check_booking_visits();
DROP TRIGGER check_exit ON visit_sessions;
DROP FUNCTION app.check_exit();
DROP TRIGGER check_entry ON visit_sessions;
DROP FUNCTION app.check_entry();
DROP FUNCTION app.visitor_restriction(UUID, UUID, TIMESTAMPTZ);
DROP INDEX visitor_restrictions_list_idx;
ALTER TABLE visitor_restrictions DROP COLUMN contact_hint;
DELETE FROM role_permissions WHERE permission_key = 'gate.exception.authorize';
DELETE FROM permissions WHERE key = 'gate.exception.authorize';
