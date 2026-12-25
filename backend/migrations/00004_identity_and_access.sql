-- +goose Up
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    employee_id UUID,
    display_name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('invited', 'active', 'suspended')),
    password_hash TEXT,
    password_changed_at TIMESTAMPTZ,
    failed_login_count INTEGER NOT NULL DEFAULT 0,
    locked_until TIMESTAMPTZ,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id)
);
CREATE UNIQUE INDEX one_user_per_employee ON users (tenant_id, employee_id) WHERE employee_id IS NOT NULL;
CALL app.protect_tenant_table('users');

-- What a person signs in with. value is normalized: lower-case email or E.164 mobile.
CREATE TABLE user_identities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    user_id UUID NOT NULL,
    identity_type TEXT NOT NULL CHECK (identity_type IN ('email', 'mobile', 'oidc')),
    issuer TEXT NOT NULL DEFAULT '',
    value TEXT NOT NULL,
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, identity_type, issuer, value),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id),
    CHECK ((identity_type = 'oidc') = (issuer <> ''))
);
CREATE INDEX user_identities_user_idx ON user_identities (tenant_id, user_id);
CALL app.protect_tenant_table('user_identities', 'SELECT, INSERT, UPDATE, DELETE');

-- A phone, tablet or browser that staff sign in on. Peripherals are in gate_devices.
CREATE TABLE registered_devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    location_id UUID NOT NULL,
    name TEXT NOT NULL,
    platform TEXT NOT NULL CHECK (platform IN ('ios', 'android', 'web')),
    credential_hash BYTEA NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'revoked')),
    registered_by UUID NOT NULL,
    approved_by UUID,
    approved_at TIMESTAMPTZ,
    revoked_by UUID,
    revoked_at TIMESTAMPTZ,
    last_seen_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id),
    FOREIGN KEY (tenant_id, registered_by) REFERENCES users (tenant_id, id),
    FOREIGN KEY (tenant_id, approved_by) REFERENCES users (tenant_id, id),
    FOREIGN KEY (tenant_id, revoked_by) REFERENCES users (tenant_id, id),
    CHECK (status <> 'active' OR approved_at IS NOT NULL),
    CHECK ((status = 'revoked') = (revoked_at IS NOT NULL))
);
CREATE INDEX registered_devices_location_idx ON registered_devices (tenant_id, location_id, status);
CALL app.protect_tenant_table('registered_devices');
CREATE TRIGGER check_transition BEFORE UPDATE OF status ON registered_devices
    FOR EACH ROW EXECUTE FUNCTION app.check_status_transition('pending>active', 'pending>revoked', 'active>revoked');

CREATE TABLE user_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    user_id UUID NOT NULL,
    device_id UUID,
    client_type TEXT NOT NULL CHECK (client_type IN ('web', 'employee_mobile', 'security_mobile')),
    ip_address INET,
    user_agent TEXT,
    -- While this is null and the user needs a second factor, the session can only enrol
    -- or verify one. Whether they need it is worked out on every request, never stored.
    mfa_verified_at TIMESTAMPTZ,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    revoke_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id),
    FOREIGN KEY (tenant_id, device_id) REFERENCES registered_devices (tenant_id, id)
);
CREATE INDEX user_sessions_live_idx ON user_sessions (tenant_id, user_id) WHERE revoked_at IS NULL;
CREATE INDEX user_sessions_device_idx ON user_sessions (tenant_id, device_id)
    WHERE device_id IS NOT NULL AND revoked_at IS NULL;
CALL app.protect_tenant_table('user_sessions');

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    session_id UUID NOT NULL,
    token_hash BYTEA NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, session_id) REFERENCES user_sessions (tenant_id, id)
);
CREATE UNIQUE INDEX one_unused_refresh_token_per_session ON refresh_tokens (tenant_id, session_id)
    WHERE used_at IS NULL;
CALL app.protect_tenant_table('refresh_tokens');

CREATE TABLE mfa_factors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    user_id UUID NOT NULL,
    factor_type TEXT NOT NULL DEFAULT 'totp' CHECK (factor_type IN ('totp')),
    secret_ciphertext BYTEA NOT NULL,
    confirmed_at TIMESTAMPTZ,
    -- The last accepted time step. A code cannot be used twice.
    last_used_step BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, user_id, factor_type),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id)
);
CALL app.protect_tenant_table('mfa_factors', 'SELECT, INSERT, UPDATE, DELETE');

-- Single-use links: invitations and password resets.
CREATE TABLE user_action_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    user_id UUID NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('invitation', 'password_reset')),
    token_hash BYTEA NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id)
);
CREATE UNIQUE INDEX one_unused_action_token ON user_action_tokens (tenant_id, user_id, purpose) WHERE used_at IS NULL;
CALL app.protect_tenant_table('user_action_tokens');

-- The permission catalogue is the same for every tenant and changes only by migration.
-- internal/rbac holds the matching Go constants.
CREATE TABLE permissions (
    key TEXT PRIMARY KEY CHECK (key ~ '^[a-z_]+(\.[a-z_]+)+$'),
    description TEXT NOT NULL
);
GRANT SELECT ON permissions TO gatepass_app, gatepass_worker, gatepass_platform;

INSERT INTO permissions (key, description) VALUES
    ('tenant.read', 'View company settings'),
    ('tenant.update', 'Change company settings'),
    ('settings.manage', 'Change visitor, pass and notification policies'),
    ('organization.read', 'View companies, locations, buildings, floors and departments'),
    ('organization.manage', 'Create and change companies, locations, buildings, floors and departments'),
    ('employee.read', 'View employees'),
    ('employee.create', 'Add employees'),
    ('employee.update', 'Change employee details'),
    ('employee.suspend', 'Suspend and reactivate employees'),
    ('user.read', 'View user accounts and their sessions'),
    ('user.manage', 'Suspend user accounts, end sessions and reset second factors'),
    ('role.read', 'View roles'),
    ('role.manage', 'Create roles and assign them to users'),
    ('visitor.read', 'View visitors'),
    ('visitor.create', 'Register visitors'),
    ('visitor.update', 'Change visitor details'),
    ('visitor.restrict', 'Block visitors and lift blocks'),
    ('visitor.document.read', 'Open identity documents'),
    ('visitor.document.review', 'Verify or reject identity documents'),
    ('visitor.manual_checkout', 'Close a visit without an exit scan'),
    ('booking.create', 'Create bookings'),
    ('booking.read', 'View all bookings'),
    ('booking.read.own', 'View bookings where the user is the meeting person'),
    ('booking.update', 'Change and reschedule bookings'),
    ('booking.cancel', 'Cancel bookings'),
    ('booking.approve.own', 'Approve bookings where the user is the meeting person'),
    ('booking.reject.own', 'Reject bookings where the user is the meeting person'),
    ('booking.approve.override', 'Decide a booking in place of the meeting person'),
    ('pass.read', 'View passes'),
    ('pass.issue', 'Issue and reissue passes'),
    ('pass.revoke', 'Revoke passes'),
    ('pass.template.manage', 'Design pass templates'),
    ('gate.manage', 'Create and change gates and reception desks'),
    ('gate.scan', 'Scan passes'),
    ('gate.entry.authorize', 'Authorize entry'),
    ('gate.exit.authorize', 'Authorize exit'),
    ('gate.event.read', 'View gate activity and who is inside'),
    ('device.register', 'Request registration of the device in use'),
    ('device.manage', 'Approve and revoke devices'),
    ('emergency.read', 'Open the evacuation register'),
    ('report.read', 'View reports'),
    ('report.export', 'Export reports'),
    ('audit.read', 'View the audit log'),
    ('billing.manage', 'Manage the subscription');

CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    key TEXT NOT NULL CHECK (key ~ '^[a-z][a-z0-9_]{1,62}$'),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_system BOOLEAN NOT NULL DEFAULT false,
    requires_mfa BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, key)
);
CALL app.protect_tenant_table('roles', 'SELECT, INSERT, UPDATE, DELETE');

CREATE TABLE role_permissions (
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    role_id UUID NOT NULL,
    permission_key TEXT NOT NULL REFERENCES permissions (key),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, role_id, permission_key),
    FOREIGN KEY (tenant_id, role_id) REFERENCES roles (tenant_id, id) ON DELETE CASCADE
);
CALL app.protect_tenant_table('role_permissions', 'SELECT, INSERT, DELETE');

CREATE TABLE user_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    user_id UUID NOT NULL,
    role_id UUID NOT NULL,
    -- 'restricted' applies only where role_scopes says. With no scopes it grants nothing.
    scope_mode TEXT NOT NULL DEFAULT 'restricted' CHECK (scope_mode IN ('tenant', 'restricted')),
    assigned_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, user_id, role_id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id),
    FOREIGN KEY (tenant_id, role_id) REFERENCES roles (tenant_id, id),
    FOREIGN KEY (tenant_id, assigned_by) REFERENCES users (tenant_id, id)
);
CREATE INDEX user_roles_role_idx ON user_roles (tenant_id, role_id);
CALL app.protect_tenant_table('user_roles', 'SELECT, INSERT, UPDATE, DELETE');

CREATE TABLE role_scopes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    user_role_id UUID NOT NULL,
    company_id UUID,
    location_id UUID,
    department_id UUID,
    gate_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(company_id, location_id, department_id, gate_id) = 1),
    UNIQUE NULLS NOT DISTINCT (tenant_id, user_role_id, company_id, location_id, department_id, gate_id),
    FOREIGN KEY (tenant_id, user_role_id) REFERENCES user_roles (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, company_id) REFERENCES companies (tenant_id, id),
    FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id),
    FOREIGN KEY (tenant_id, department_id) REFERENCES departments (tenant_id, id),
    FOREIGN KEY (tenant_id, gate_id) REFERENCES gates (tenant_id, id)
);
CALL app.protect_tenant_table('role_scopes', 'SELECT, INSERT, DELETE');

-- Verification of a visitor's mobile number or email, before any visitor record exists.
CREATE TABLE contact_challenges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    contact_type TEXT NOT NULL CHECK (contact_type IN ('mobile', 'email')),
    contact_hmac BYTEA NOT NULL,
    code_hmac BYTEA NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 5 CHECK (max_attempts BETWEEN 1 AND 10),
    expires_at TIMESTAMPTZ NOT NULL,
    verified_at TIMESTAMPTZ,
    superseded_at TIMESTAMPTZ,
    -- After verification the visitor holds a single-use token that proves it.
    verification_token_hash BYTEA UNIQUE,
    verification_expires_at TIMESTAMPTZ,
    verification_used_at TIMESTAMPTZ,
    ip_address INET,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (attempts <= max_attempts),
    CHECK ((verified_at IS NULL) = (verification_token_hash IS NULL)),
    CHECK ((verified_at IS NULL) = (verification_expires_at IS NULL)),
    CHECK (verification_used_at IS NULL OR verified_at IS NOT NULL)
);
CREATE INDEX contact_challenges_recent_idx ON contact_challenges (tenant_id, contact_hmac, created_at DESC);
CALL app.protect_tenant_table('contact_challenges');

-- Provisioning creates the system roles and the first administrator.
GRANT SELECT, INSERT ON users, user_identities, user_action_tokens, roles, role_permissions, user_roles
    TO gatepass_platform;
GRANT UPDATE ON user_action_tokens TO gatepass_platform;

-- +goose Down
DROP TABLE contact_challenges, role_scopes, user_roles, role_permissions, roles, permissions,
    user_action_tokens, mfa_factors, refresh_tokens, user_sessions, registered_devices,
    user_identities, users;
