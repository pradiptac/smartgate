-- +goose Up
INSERT INTO permissions (key, description) VALUES
    ('sign_in.manage', 'Set up sign-in with company accounts. Whoever can do this decides who gets in');
INSERT INTO role_permissions (tenant_id, role_id, permission_key)
SELECT tenant_id, id, 'sign_in.manage' FROM roles WHERE is_system AND key = 'tenant_admin';

-- Where the people of a tenant have their company accounts. The accounts themselves are
-- in user_identities, with the type 'oidc'.
CREATE TABLE company_sign_in (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL UNIQUE REFERENCES tenants (id),
    provider TEXT NOT NULL CHECK (provider IN ('microsoft', 'google')),
    -- The ID of a Microsoft directory, or the domain of a Google Workspace.
    directory TEXT NOT NULL CHECK (directory <> ''),
    client_id TEXT NOT NULL CHECK (client_id <> ''),
    client_secret_ciphertext BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CALL app.protect_tenant_table('company_sign_in', 'SELECT, INSERT, UPDATE, DELETE');
-- The worker has nothing to do with it.
REVOKE ALL ON company_sign_in FROM gatepass_worker;

CREATE UNIQUE INDEX one_company_account_per_user ON user_identities (tenant_id, user_id, issuer) WHERE identity_type = 'oidc';

-- +goose Down
DROP INDEX one_company_account_per_user;
DELETE FROM user_identities WHERE identity_type = 'oidc';
DROP TABLE company_sign_in;
DELETE FROM role_permissions WHERE permission_key = 'sign_in.manage';
DELETE FROM permissions WHERE key = 'sign_in.manage';
