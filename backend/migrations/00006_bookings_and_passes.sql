-- +goose Up
CREATE TABLE visitor_bookings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    visitor_id UUID NOT NULL,
    employee_id UUID NOT NULL,
    location_id UUID NOT NULL,
    category_id UUID,
    source TEXT NOT NULL CHECK (source IN ('online', 'invitation', 'reception', 'walk_in')),
    purpose TEXT NOT NULL,
    notes TEXT,
    scheduled_start TIMESTAMPTZ NOT NULL,
    scheduled_end TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'pending_approval'
        CHECK (status IN ('draft', 'pending_approval', 'approved', 'rejected', 'cancelled', 'expired', 'no_show', 'completed')),
    -- Lets the visitor follow the booking without an account. Only the hash is kept.
    public_token_hash BYTEA UNIQUE,
    created_by UUID,
    submitted_at TIMESTAMPTZ,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (scheduled_end IS NULL OR scheduled_end > scheduled_start),
    CHECK (status = 'draft' OR submitted_at IS NOT NULL OR status = 'cancelled'),
    CHECK (status NOT IN ('approved', 'rejected', 'no_show', 'completed') OR decided_at IS NOT NULL),
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES visitors (tenant_id, id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id),
    FOREIGN KEY (tenant_id, category_id) REFERENCES visitor_categories (tenant_id, id),
    FOREIGN KEY (tenant_id, created_by) REFERENCES users (tenant_id, id)
);
CREATE INDEX bookings_host_schedule_idx ON visitor_bookings (tenant_id, employee_id, scheduled_start DESC);
CREATE INDEX bookings_location_schedule_idx ON visitor_bookings (tenant_id, location_id, scheduled_start DESC);
CREATE INDEX bookings_visitor_idx ON visitor_bookings (tenant_id, visitor_id, scheduled_start DESC);
CREATE INDEX bookings_pending_idx ON visitor_bookings (tenant_id, scheduled_start) WHERE status = 'pending_approval';
CALL app.protect_tenant_table('visitor_bookings');
CREATE TRIGGER check_transition BEFORE UPDATE OF status ON visitor_bookings
    FOR EACH ROW EXECUTE FUNCTION app.check_status_transition(
        'draft>pending_approval', 'draft>cancelled',
        'pending_approval>approved', 'pending_approval>rejected',
        'pending_approval>cancelled', 'pending_approval>expired',
        -- A reschedule needs a fresh decision.
        'approved>pending_approval',
        'approved>cancelled', 'approved>expired', 'approved>no_show', 'approved>completed');

-- Everyone on the booking, the primary visitor included. See ADR-0003.
CREATE TABLE booking_visitors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    booking_id UUID NOT NULL,
    visitor_id UUID NOT NULL,
    is_primary BOOLEAN NOT NULL DEFAULT false,
    identity_review_status TEXT NOT NULL DEFAULT 'pending'
        CHECK (identity_review_status IN ('not_required', 'pending', 'verified', 'rejected')),
    identity_reviewed_at TIMESTAMPTZ,
    identity_reviewed_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, booking_id, id),
    UNIQUE (tenant_id, booking_id, visitor_id),
    CHECK ((identity_review_status IN ('verified', 'rejected')) = (identity_reviewed_at IS NOT NULL)),
    CHECK ((identity_reviewed_at IS NULL) = (identity_reviewed_by IS NULL)),
    FOREIGN KEY (tenant_id, booking_id) REFERENCES visitor_bookings (tenant_id, id),
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES visitors (tenant_id, id),
    FOREIGN KEY (tenant_id, identity_reviewed_by) REFERENCES users (tenant_id, id)
);
CREATE UNIQUE INDEX one_primary_visitor_per_booking ON booking_visitors (tenant_id, booking_id) WHERE is_primary;
CREATE INDEX booking_visitors_visitor_idx ON booking_visitors (tenant_id, visitor_id);
CALL app.protect_tenant_table('booking_visitors', 'SELECT, INSERT, UPDATE, DELETE');

-- Rescheduling asks again, so a booking can have several decisions but one open request.
CREATE TABLE booking_approvals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    booking_id UUID NOT NULL,
    approver_employee_id UUID NOT NULL,
    decision TEXT NOT NULL DEFAULT 'pending' CHECK (decision IN ('pending', 'approved', 'rejected', 'superseded')),
    is_override BOOLEAN NOT NULL DEFAULT false,
    decided_by UUID,
    comment TEXT,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK ((decision IN ('approved', 'rejected')) = (decided_at IS NOT NULL)),
    CHECK ((decided_at IS NULL) = (decided_by IS NULL)),
    CHECK ((decision <> 'rejected' AND NOT is_override) OR coalesce(trim(comment), '') <> ''),
    FOREIGN KEY (tenant_id, booking_id) REFERENCES visitor_bookings (tenant_id, id),
    FOREIGN KEY (tenant_id, approver_employee_id) REFERENCES employees (tenant_id, id),
    FOREIGN KEY (tenant_id, decided_by) REFERENCES users (tenant_id, id)
);
CREATE UNIQUE INDEX one_open_approval_per_booking ON booking_approvals (tenant_id, booking_id) WHERE decision = 'pending';
CREATE INDEX booking_approvals_pending_idx ON booking_approvals (tenant_id, approver_employee_id) WHERE decision = 'pending';
CREATE INDEX booking_approvals_booking_idx ON booking_approvals (tenant_id, booking_id, created_at);
CALL app.protect_tenant_table('booking_approvals');

CREATE TABLE booking_status_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    booking_id UUID NOT NULL,
    from_status TEXT,
    to_status TEXT NOT NULL,
    changed_by UUID,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, booking_id) REFERENCES visitor_bookings (tenant_id, id),
    FOREIGN KEY (tenant_id, changed_by) REFERENCES users (tenant_id, id)
);
CREATE INDEX booking_status_history_booking_idx ON booking_status_history (tenant_id, booking_id, created_at);
CALL app.protect_tenant_table('booking_status_history', 'SELECT, INSERT');

-- Which documents were presented by which person for this visit.
CREATE TABLE booking_attachments (
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    booking_visitor_id UUID NOT NULL,
    document_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, booking_visitor_id, document_id),
    FOREIGN KEY (tenant_id, booking_visitor_id) REFERENCES booking_visitors (tenant_id, id),
    FOREIGN KEY (tenant_id, document_id) REFERENCES visitor_documents (tenant_id, id)
);
CREATE INDEX booking_attachments_document_idx ON booking_attachments (tenant_id, document_id);
CALL app.protect_tenant_table('booking_attachments', 'SELECT, INSERT, DELETE');

CREATE TABLE booking_reschedule_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    booking_id UUID NOT NULL,
    requested_by TEXT NOT NULL CHECK (requested_by IN ('visitor', 'staff')),
    requested_by_user_id UUID,
    proposed_start TIMESTAMPTZ NOT NULL,
    proposed_end TIMESTAMPTZ,
    reason TEXT,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined', 'withdrawn')),
    decided_by UUID,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (proposed_end IS NULL OR proposed_end > proposed_start),
    CHECK ((requested_by = 'staff') = (requested_by_user_id IS NOT NULL)),
    FOREIGN KEY (tenant_id, booking_id) REFERENCES visitor_bookings (tenant_id, id),
    FOREIGN KEY (tenant_id, requested_by_user_id) REFERENCES users (tenant_id, id),
    FOREIGN KEY (tenant_id, decided_by) REFERENCES users (tenant_id, id)
);
CREATE UNIQUE INDEX one_open_reschedule_per_booking ON booking_reschedule_requests (tenant_id, booking_id)
    WHERE status = 'pending';
CALL app.protect_tenant_table('booking_reschedule_requests');

CREATE TABLE pass_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    name TEXT NOT NULL,
    is_default BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX pass_templates_name_idx ON pass_templates (tenant_id, lower(name));
CREATE UNIQUE INDEX one_default_pass_template ON pass_templates (tenant_id) WHERE is_default;
CALL app.protect_tenant_table('pass_templates');

-- Versions never change, so an old pass can always be printed as it was issued.
CREATE TABLE pass_template_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    template_id UUID NOT NULL,
    version INTEGER NOT NULL CHECK (version > 0),
    layout JSONB NOT NULL,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, template_id, version),
    FOREIGN KEY (tenant_id, template_id) REFERENCES pass_templates (tenant_id, id),
    FOREIGN KEY (tenant_id, created_by) REFERENCES users (tenant_id, id)
);
CALL app.protect_tenant_table('pass_template_versions', 'SELECT, INSERT');

CREATE TABLE visitor_passes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    booking_id UUID NOT NULL,
    booking_visitor_id UUID NOT NULL,
    template_version_id UUID,
    -- Printed on the badge for people to read out. It opens nothing.
    pass_number TEXT NOT NULL,
    token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked', 'expired', 'consumed')),
    valid_from TIMESTAMPTZ NOT NULL,
    valid_until TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    revoked_by UUID,
    revoke_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, booking_visitor_id, id),
    UNIQUE (tenant_id, pass_number),
    CHECK (valid_until > valid_from),
    CHECK ((status = 'revoked') = (revoked_at IS NOT NULL)),
    -- Three columns, so that the person must be on the same booking as the pass.
    FOREIGN KEY (tenant_id, booking_id, booking_visitor_id) REFERENCES booking_visitors (tenant_id, booking_id, id),
    FOREIGN KEY (tenant_id, template_version_id) REFERENCES pass_template_versions (tenant_id, id),
    FOREIGN KEY (tenant_id, revoked_by) REFERENCES users (tenant_id, id)
);
CREATE UNIQUE INDEX one_active_pass_per_person ON visitor_passes (tenant_id, booking_visitor_id) WHERE status = 'active';
CREATE INDEX visitor_passes_booking_idx ON visitor_passes (tenant_id, booking_id);
CREATE INDEX visitor_passes_expiry_idx ON visitor_passes (tenant_id, valid_until) WHERE status = 'active';
CALL app.protect_tenant_table('visitor_passes');
CREATE TRIGGER check_transition BEFORE UPDATE OF status ON visitor_passes
    FOR EACH ROW EXECUTE FUNCTION app.check_status_transition(
        'active>revoked', 'active>expired', 'active>consumed');

CREATE TABLE pass_issuance_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    pass_id UUID NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('issued', 'reissued', 'revoked', 'printed', 'link_sent')),
    replaces_pass_id UUID,
    actor_user_id UUID,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, pass_id) REFERENCES visitor_passes (tenant_id, id),
    FOREIGN KEY (tenant_id, replaces_pass_id) REFERENCES visitor_passes (tenant_id, id),
    FOREIGN KEY (tenant_id, actor_user_id) REFERENCES users (tenant_id, id)
);
CREATE INDEX pass_issuance_history_pass_idx ON pass_issuance_history (tenant_id, pass_id, created_at);
CALL app.protect_tenant_table('pass_issuance_history', 'SELECT, INSERT');

-- +goose Down
DROP TABLE pass_issuance_history, visitor_passes, pass_template_versions, pass_templates,
    booking_reschedule_requests, booking_attachments, booking_status_history, booking_approvals,
    booking_visitors, visitor_bookings;
