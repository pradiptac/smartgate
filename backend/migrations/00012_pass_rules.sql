-- +goose Up
-- Why a pass was withdrawn, so that whoever holds it can be told what to do next. The
-- reason that staff give is not shown to visitors.
ALTER TABLE visitor_passes
    ADD COLUMN revoke_cause TEXT CHECK (revoke_cause IN ('staff', 'replaced', 'moved', 'cancelled')),
    ADD CHECK ((status = 'revoked') = (revoke_cause IS NOT NULL)),
    ADD CHECK (revoke_cause IS DISTINCT FROM 'staff' OR (revoked_by IS NOT NULL AND coalesce(trim(revoke_reason), '') <> ''));
COMMENT ON COLUMN visitor_passes.template_version_id IS 'The design that the pass was issued with. Empty means the standard design.';

ALTER TABLE pass_issuance_history
    DROP CONSTRAINT pass_issuance_history_action_check,
    ADD CONSTRAINT pass_issuance_history_action_check
        CHECK (action IN ('issued', 'reissued', 'revoked', 'expired', 'printed', 'link_sent')),
    -- Several entries can be written at the same moment, so the order is kept as well.
    ADD COLUMN position BIGINT GENERATED ALWAYS AS IDENTITY;

CREATE INDEX visitor_passes_list_idx ON visitor_passes (tenant_id, valid_from DESC, id DESC);

-- A pass exists for an approved visit only, and for nobody who has already come in: one
-- entry for each person on a booking.
-- +goose StatementBegin
CREATE FUNCTION app.check_new_pass() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM visitor_bookings b
                   WHERE b.tenant_id = NEW.tenant_id AND b.id = NEW.booking_id AND b.status = 'approved') THEN
        RAISE EXCEPTION 'a pass needs an approved booking'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'pass_needs_approval';
    END IF;
    IF EXISTS (SELECT 1 FROM visit_sessions v
               WHERE v.tenant_id = NEW.tenant_id AND v.booking_visitor_id = NEW.booking_visitor_id) THEN
        RAISE EXCEPTION 'this person has already come in'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'pass_before_entry';
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
-- After the insert, so that row-level security answers first.
CREATE TRIGGER check_new_pass AFTER INSERT ON visitor_passes
    FOR EACH ROW EXECUTE FUNCTION app.check_new_pass();

-- A booking cannot lose its approval, or move to another time or place, while a pass for it
-- still opens a gate. The code has to withdraw the passes first.
-- +goose StatementBegin
CREATE FUNCTION app.check_booking_passes() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.status = 'approved'
       AND (NEW.status, NEW.scheduled_start, NEW.scheduled_end, NEW.location_id)
           IS DISTINCT FROM (OLD.status, OLD.scheduled_start, OLD.scheduled_end, OLD.location_id)
       AND EXISTS (SELECT 1 FROM visitor_passes p
                   WHERE p.tenant_id = NEW.tenant_id AND p.booking_id = NEW.id AND p.status = 'active') THEN
        RAISE EXCEPTION 'a booking with active passes cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'booking_has_active_passes';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER check_booking_passes BEFORE UPDATE OF status, scheduled_start, scheduled_end, location_id ON visitor_bookings
    FOR EACH ROW EXECUTE FUNCTION app.check_booking_passes();

-- +goose Down
DROP TRIGGER check_booking_passes ON visitor_bookings;
DROP FUNCTION app.check_booking_passes();
DROP TRIGGER check_new_pass ON visitor_passes;
DROP FUNCTION app.check_new_pass();
DROP INDEX visitor_passes_list_idx;
ALTER TABLE pass_issuance_history
    DROP COLUMN position,
    DROP CONSTRAINT pass_issuance_history_action_check,
    ADD CONSTRAINT pass_issuance_history_action_check
        CHECK (action IN ('issued', 'reissued', 'revoked', 'printed', 'link_sent')) NOT VALID;
COMMENT ON COLUMN visitor_passes.template_version_id IS NULL;
ALTER TABLE visitor_passes DROP COLUMN revoke_cause;
