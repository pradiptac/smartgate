-- +goose Up
-- Every open request has a deadline, and every visit an end, so that nothing stays open.
ALTER TABLE booking_approvals ADD COLUMN expires_at TIMESTAMPTZ NOT NULL;
ALTER TABLE visitor_bookings ALTER COLUMN scheduled_end SET NOT NULL;

-- The time that a visit was moved away from, so that whoever decides sees what changes.
ALTER TABLE booking_reschedule_requests
    ALTER COLUMN proposed_end SET NOT NULL,
    ADD COLUMN previous_start TIMESTAMPTZ NOT NULL,
    ADD COLUMN previous_end TIMESTAMPTZ NOT NULL;

-- Several changes can happen at the same moment, so the order is kept as well.
ALTER TABLE booking_status_history ADD COLUMN position BIGINT GENERATED ALWAYS AS IDENTITY;

-- A booking becomes approved only together with a decision of the same moment. Who may
-- decide is checked on that decision (see app.check_approver).
-- +goose StatementBegin
CREATE FUNCTION app.check_booking_decision() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.status IN ('approved', 'rejected') AND NEW.status <> OLD.status AND NOT EXISTS (
        SELECT 1 FROM booking_approvals a
        WHERE a.tenant_id = NEW.tenant_id AND a.booking_id = NEW.id AND a.decision = NEW.status
          AND a.decided_at = NEW.decided_at AND a.approver_employee_id = NEW.employee_id) THEN
        RAISE EXCEPTION 'a booking cannot be % without a decision', NEW.status
            USING ERRCODE = 'check_violation', CONSTRAINT = 'booking_has_a_decision';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER check_booking_decision BEFORE UPDATE OF status ON visitor_bookings
    FOR EACH ROW EXECUTE FUNCTION app.check_booking_decision();

-- Whether an employee can answer requests: active, with an active account whose role
-- allows it. The requests of everyone else go to the fallback queue.
-- +goose StatementBegin
CREATE FUNCTION app.can_answer_requests(p_tenant UUID, p_employee UUID) RETURNS BOOLEAN
LANGUAGE sql STABLE
AS $$
    SELECT EXISTS (
        SELECT 1 FROM employees e
        JOIN users u ON u.tenant_id = e.tenant_id AND u.employee_id = e.id AND u.status = 'active'
        JOIN user_roles ur ON ur.tenant_id = u.tenant_id AND ur.user_id = u.id
        JOIN role_permissions rp ON rp.tenant_id = ur.tenant_id AND rp.role_id = ur.role_id
                                AND rp.permission_key = 'booking.approve.own'
        WHERE e.tenant_id = p_tenant AND e.id = p_employee AND e.status = 'active'
          AND (ur.scope_mode = 'tenant' OR EXISTS (
                SELECT 1 FROM role_scopes rs WHERE rs.tenant_id = ur.tenant_id AND rs.user_role_id = ur.id)))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION app.can_answer_requests(UUID, UUID) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.can_answer_requests(UUID, UUID) TO gatepass_app, gatepass_worker;

-- +goose Down
DROP FUNCTION app.can_answer_requests(UUID, UUID);
DROP TRIGGER check_booking_decision ON visitor_bookings;
DROP FUNCTION app.check_booking_decision();
ALTER TABLE booking_status_history DROP COLUMN position;
ALTER TABLE booking_reschedule_requests
    ALTER COLUMN proposed_end DROP NOT NULL, DROP COLUMN previous_start, DROP COLUMN previous_end;
ALTER TABLE visitor_bookings ALTER COLUMN scheduled_end DROP NOT NULL;
ALTER TABLE booking_approvals DROP COLUMN expires_at;
