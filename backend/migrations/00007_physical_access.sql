-- +goose Up
-- Peripherals at a gate or desk: scanners, printers, controllers. Unused until the
-- hardware phase, and the core workflow never depends on them.
CREATE TABLE gate_devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    gate_id UUID,
    reception_desk_id UUID,
    device_type TEXT NOT NULL CHECK (device_type IN ('qr_scanner', 'badge_printer', 'access_controller', 'other')),
    name TEXT NOT NULL,
    adapter TEXT NOT NULL,
    configuration JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (num_nonnulls(gate_id, reception_desk_id) = 1),
    FOREIGN KEY (tenant_id, gate_id) REFERENCES gates (tenant_id, id),
    FOREIGN KEY (tenant_id, reception_desk_id) REFERENCES reception_desks (tenant_id, id)
);
CALL app.protect_tenant_table('gate_devices');

-- The gates a registered phone or browser may scan at.
CREATE TABLE gate_device_assignments (
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    device_id UUID NOT NULL,
    gate_id UUID NOT NULL,
    assigned_by UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, device_id, gate_id),
    FOREIGN KEY (tenant_id, device_id) REFERENCES registered_devices (tenant_id, id),
    FOREIGN KEY (tenant_id, gate_id) REFERENCES gates (tenant_id, id),
    FOREIGN KEY (tenant_id, assigned_by) REFERENCES users (tenant_id, id)
);
CREATE INDEX gate_device_assignments_gate_idx ON gate_device_assignments (tenant_id, gate_id);
CALL app.protect_tenant_table('gate_device_assignments', 'SELECT, INSERT, DELETE');

CREATE TABLE access_policies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    location_id UUID,
    name TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id)
);
CREATE UNIQUE INDEX access_policies_name_idx ON access_policies (tenant_id, lower(name));
CALL app.protect_tenant_table('access_policies');

CREATE TABLE access_policy_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    policy_id UUID NOT NULL,
    category_id UUID,
    gate_id UUID,
    effect TEXT NOT NULL CHECK (effect IN ('allow', 'deny')),
    days_of_week SMALLINT[] CHECK (days_of_week <@ ARRAY[1, 2, 3, 4, 5, 6, 7]::smallint[]),
    start_time TIME,
    end_time TIME,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK ((start_time IS NULL) = (end_time IS NULL)),
    FOREIGN KEY (tenant_id, policy_id) REFERENCES access_policies (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, category_id) REFERENCES visitor_categories (tenant_id, id),
    FOREIGN KEY (tenant_id, gate_id) REFERENCES gates (tenant_id, id)
);
CREATE INDEX access_policy_rules_policy_idx ON access_policy_rules (tenant_id, policy_id);
CALL app.protect_tenant_table('access_policy_rules', 'SELECT, INSERT, UPDATE, DELETE');

CREATE TABLE visit_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    booking_id UUID NOT NULL,
    booking_visitor_id UUID NOT NULL,
    pass_id UUID NOT NULL,
    location_id UUID NOT NULL,
    status TEXT NOT NULL DEFAULT 'inside' CHECK (status IN ('inside', 'checked_out', 'exception_closed')),
    checked_in_at TIMESTAMPTZ NOT NULL,
    checked_in_gate_id UUID NOT NULL,
    checked_out_at TIMESTAMPTZ,
    checked_out_gate_id UUID,
    closed_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK ((status = 'inside') = (checked_out_at IS NULL)),
    CHECK (checked_out_at IS NULL OR checked_out_at >= checked_in_at),
    CHECK (status <> 'checked_out' OR checked_out_gate_id IS NOT NULL),
    CHECK (status <> 'exception_closed' OR coalesce(trim(closed_reason), '') <> ''),
    FOREIGN KEY (tenant_id, booking_id, booking_visitor_id) REFERENCES booking_visitors (tenant_id, booking_id, id),
    -- The pass must be this person's own.
    FOREIGN KEY (tenant_id, booking_visitor_id, pass_id) REFERENCES visitor_passes (tenant_id, booking_visitor_id, id),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id),
    FOREIGN KEY (tenant_id, checked_in_gate_id) REFERENCES gates (tenant_id, id),
    FOREIGN KEY (tenant_id, checked_out_gate_id) REFERENCES gates (tenant_id, id)
);
-- These two indexes are what finally stops a double entry, whatever the code does.
CREATE UNIQUE INDEX one_open_visit_per_person ON visit_sessions (tenant_id, booking_visitor_id) WHERE status = 'inside';
CREATE UNIQUE INDEX one_entry_per_pass ON visit_sessions (tenant_id, pass_id);
CREATE INDEX visit_sessions_inside_idx ON visit_sessions (tenant_id, location_id, checked_in_at) WHERE status = 'inside';
CREATE INDEX visit_sessions_history_idx ON visit_sessions (tenant_id, checked_in_at DESC);
CREATE INDEX visit_sessions_booking_idx ON visit_sessions (tenant_id, booking_id);
CALL app.protect_tenant_table('visit_sessions');
CREATE TRIGGER check_transition BEFORE UPDATE OF status ON visit_sessions
    FOR EACH ROW EXECUTE FUNCTION app.check_status_transition('inside>checked_out', 'inside>exception_closed');

-- See ADR-0004. An unknown code is recorded as a denial without a booking or pass.
CREATE TABLE gate_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    event_type TEXT NOT NULL CHECK (event_type IN ('entry', 'exit', 'denied', 'manual_exception')),
    direction TEXT NOT NULL CHECK (direction IN ('entry', 'exit')),
    decision_code TEXT NOT NULL,
    visit_session_id UUID,
    booking_id UUID,
    pass_id UUID,
    gate_id UUID NOT NULL,
    operator_user_id UUID NOT NULL,
    device_id UUID,
    idempotency_key TEXT,
    reason TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (event_type = 'denied' OR num_nulls(visit_session_id, booking_id, pass_id) = 0),
    CHECK (event_type NOT IN ('entry', 'exit') OR direction = event_type),
    CHECK (event_type <> 'manual_exception' OR coalesce(trim(reason), '') <> ''),
    FOREIGN KEY (tenant_id, visit_session_id) REFERENCES visit_sessions (tenant_id, id),
    FOREIGN KEY (tenant_id, booking_id) REFERENCES visitor_bookings (tenant_id, id),
    FOREIGN KEY (tenant_id, pass_id) REFERENCES visitor_passes (tenant_id, id),
    FOREIGN KEY (tenant_id, gate_id) REFERENCES gates (tenant_id, id),
    FOREIGN KEY (tenant_id, operator_user_id) REFERENCES users (tenant_id, id),
    FOREIGN KEY (tenant_id, device_id) REFERENCES registered_devices (tenant_id, id)
);
CREATE UNIQUE INDEX gate_event_idempotency_idx ON gate_events (tenant_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX gate_events_gate_idx ON gate_events (tenant_id, gate_id, occurred_at DESC);
CREATE INDEX gate_events_time_idx ON gate_events (tenant_id, occurred_at DESC);
CREATE INDEX gate_events_booking_idx ON gate_events (tenant_id, booking_id) WHERE booking_id IS NOT NULL;
CALL app.protect_tenant_table('gate_events', 'SELECT, INSERT');
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE ON gate_events
    FOR EACH ROW EXECUTE FUNCTION app.reject_change();

-- A supervisor's look at an unusual event. The event itself never changes.
CREATE TABLE gate_event_reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    gate_event_id UUID NOT NULL,
    reviewer_user_id UUID NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('accepted', 'follow_up')),
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, gate_event_id) REFERENCES gate_events (tenant_id, id),
    FOREIGN KEY (tenant_id, reviewer_user_id) REFERENCES users (tenant_id, id)
);
CREATE INDEX gate_event_reviews_event_idx ON gate_event_reviews (tenant_id, gate_event_id);
CALL app.protect_tenant_table('gate_event_reviews', 'SELECT, INSERT');

-- +goose Down
DROP TABLE gate_event_reviews, gate_events, visit_sessions, access_policy_rules, access_policies,
    gate_device_assignments, gate_devices;
