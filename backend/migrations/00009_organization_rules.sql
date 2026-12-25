-- +goose Up
ALTER TABLE floors ADD COLUMN status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive'));

-- Only the meeting person decides, and only while they are an active employee. An override
-- by an administrator is marked as one. The share lock makes a deactivation that runs at
-- the same moment wait, or makes this decision see it.
-- +goose StatementBegin
CREATE FUNCTION app.check_approver() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.decision NOT IN ('approved', 'rejected') OR NEW.is_override THEN
        RETURN NEW;
    END IF;
    PERFORM 1 FROM employees e
    WHERE e.tenant_id = NEW.tenant_id AND e.id = NEW.approver_employee_id AND e.status = 'active'
    FOR SHARE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'the approver is not an active employee'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'approver_is_active';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM users u WHERE u.tenant_id = NEW.tenant_id AND u.id = NEW.decided_by
                   AND u.employee_id = NEW.approver_employee_id) THEN
        RAISE EXCEPTION 'only the meeting person decides'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'approver_is_meeting_person';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER check_approver BEFORE INSERT OR UPDATE OF decision, is_override, decided_by, approver_employee_id
    ON booking_approvals FOR EACH ROW EXECUTE FUNCTION app.check_approver();

-- +goose Down
DROP TRIGGER check_approver ON booking_approvals;
DROP FUNCTION app.check_approver();
ALTER TABLE floors DROP COLUMN status;
