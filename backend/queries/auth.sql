-- name: FindLoginUser :one
SELECT u.id, u.status, u.password_hash, u.failed_login_count, u.locked_until,
       coalesce(e.status = 'active', true)::boolean AS employee_active
FROM user_identities i
JOIN users u ON u.tenant_id = i.tenant_id AND u.id = i.user_id
LEFT JOIN employees e ON e.tenant_id = u.tenant_id AND e.id = u.employee_id
WHERE i.tenant_id = @tenant_id AND i.identity_type = @identity_type AND i.value = @value
  AND i.verified_at IS NOT NULL;

-- name: RecordLoginFailure :exec
-- The count restarts once a lock has run out, so an account is never locked for good.
UPDATE users
SET failed_login_count = CASE WHEN locked_until <= @now::timestamptz THEN 1 ELSE failed_login_count + 1 END,
    locked_until = CASE
        WHEN locked_until <= @now::timestamptz THEN NULL
        WHEN failed_login_count + 1 >= @max_failures::int THEN @lock_until::timestamptz
        ELSE locked_until END
WHERE tenant_id = @tenant_id AND id = @id;

-- name: RecordLoginSuccess :exec
UPDATE users SET failed_login_count = 0, locked_until = NULL, last_login_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetPassword :exec
UPDATE users
SET password_hash = @password_hash::text, password_changed_at = @now::timestamptz,
    failed_login_count = 0, locked_until = NULL,
    status = CASE WHEN status = 'invited' THEN 'active' ELSE status END
WHERE tenant_id = @tenant_id AND id = @id;

-- name: CreateSession :one
INSERT INTO user_sessions (tenant_id, user_id, device_id, client_type, ip_address, user_agent, last_seen_at, expires_at)
VALUES (@tenant_id, @user_id, @device_id, @client_type, @ip_address, @user_agent, @now::timestamptz, @expires_at)
RETURNING id;

-- name: GetSessionPrincipal :one
SELECT s.id AS session_id, s.user_id, s.device_id, s.client_type, d.status AS device_status, s.last_seen_at, s.expires_at,
       s.mfa_verified_at, u.display_name, u.employee_id, u.locked_until, t.name AS tenant_name, t.slug AS tenant_slug,
       EXISTS (SELECT 1 FROM mfa_factors f
               WHERE f.tenant_id = s.tenant_id AND f.user_id = s.user_id AND f.confirmed_at IS NOT NULL) AS has_mfa
FROM user_sessions s
JOIN users u ON u.tenant_id = s.tenant_id AND u.id = s.user_id
JOIN tenants t ON t.id = s.tenant_id
LEFT JOIN employees e ON e.tenant_id = u.tenant_id AND e.id = u.employee_id
LEFT JOIN registered_devices d ON d.tenant_id = s.tenant_id AND d.id = s.device_id
WHERE s.tenant_id = @tenant_id AND s.id = @session_id AND s.user_id = @user_id
  AND s.revoked_at IS NULL AND s.expires_at > @now::timestamptz
  AND u.status = 'active' AND t.status = 'active'
  AND (e.id IS NULL OR e.status = 'active')
  AND (d.id IS NULL OR d.status <> 'revoked');

-- name: LockSession :one
SELECT id, user_id, client_type, expires_at, revoked_at
FROM user_sessions
WHERE tenant_id = @tenant_id AND id = @id
FOR UPDATE;

-- name: TouchSession :exec
UPDATE user_sessions SET last_seen_at = @now::timestamptz WHERE tenant_id = @tenant_id AND id = @id;

-- name: CompleteMFA :exec
UPDATE user_sessions SET mfa_verified_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id;

-- name: BindSessionDevice :exec
UPDATE user_sessions SET device_id = @device_id::uuid WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListLiveSessions :many
SELECT id, client_type, device_id, ip_address, user_agent, created_at, last_seen_at, expires_at
FROM user_sessions
WHERE tenant_id = @tenant_id AND user_id = @user_id AND revoked_at IS NULL AND expires_at > @now::timestamptz
ORDER BY last_seen_at DESC;

-- name: RevokeSession :execrows
UPDATE user_sessions SET revoked_at = @now::timestamptz, revoke_reason = @reason::text
WHERE tenant_id = @tenant_id AND id = @id AND user_id = @user_id AND revoked_at IS NULL;

-- name: RevokeUserSessions :execrows
UPDATE user_sessions SET revoked_at = @now::timestamptz, revoke_reason = @reason::text
WHERE tenant_id = @tenant_id AND user_id = @user_id AND revoked_at IS NULL;

-- name: RevokeDeviceSessions :execrows
UPDATE user_sessions SET revoked_at = @now::timestamptz, revoke_reason = 'device_revoked'
WHERE tenant_id = @tenant_id AND device_id = @device_id::uuid AND revoked_at IS NULL;

-- name: RevokeExcessSessions :exec
UPDATE user_sessions AS target SET revoked_at = @now::timestamptz, revoke_reason = 'session_limit'
WHERE target.tenant_id = @tenant_id AND target.id IN (
    SELECT s.id FROM user_sessions s
    WHERE s.tenant_id = @tenant_id AND s.user_id = @user_id AND s.revoked_at IS NULL AND s.expires_at > @now::timestamptz
    ORDER BY s.last_seen_at DESC, s.created_at DESC
    OFFSET @keep::int);

-- name: InsertRefreshToken :exec
INSERT INTO refresh_tokens (tenant_id, session_id, token_hash, expires_at)
VALUES (@tenant_id, @session_id, @token_hash, @expires_at);

-- name: FindRefreshToken :one
SELECT id, session_id FROM refresh_tokens WHERE tenant_id = @tenant_id AND token_hash = @token_hash;

-- name: GetRefreshToken :one
SELECT id, session_id, expires_at, used_at FROM refresh_tokens WHERE tenant_id = @tenant_id AND id = @id;

-- name: UseRefreshTokens :exec
UPDATE refresh_tokens SET used_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND session_id = @session_id AND used_at IS NULL;

-- name: GetMFAFactor :one
SELECT id, secret_ciphertext, confirmed_at, last_used_step FROM mfa_factors
WHERE tenant_id = @tenant_id AND user_id = @user_id AND factor_type = 'totp'
FOR UPDATE;

-- name: ReplaceUnconfirmedMFAFactor :execrows
INSERT INTO mfa_factors (tenant_id, user_id, secret_ciphertext)
VALUES (@tenant_id, @user_id, @secret_ciphertext)
ON CONFLICT (tenant_id, user_id, factor_type) DO UPDATE SET secret_ciphertext = excluded.secret_ciphertext
WHERE mfa_factors.confirmed_at IS NULL;

-- name: AcceptMFACode :exec
UPDATE mfa_factors SET confirmed_at = coalesce(confirmed_at, @now::timestamptz), last_used_step = @step
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteMFAFactors :execrows
DELETE FROM mfa_factors WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: SupersedeActionTokens :exec
UPDATE user_action_tokens SET used_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND user_id = @user_id AND used_at IS NULL;

-- name: InsertActionToken :exec
INSERT INTO user_action_tokens (tenant_id, user_id, purpose, token_hash, expires_at)
VALUES (@tenant_id, @user_id, @purpose, @token_hash, @expires_at);

-- name: UseActionToken :one
UPDATE user_action_tokens t SET used_at = @now::timestamptz
FROM users u
WHERE t.tenant_id = @tenant_id AND t.token_hash = @token_hash AND t.used_at IS NULL AND t.expires_at > @now::timestamptz
  AND u.tenant_id = t.tenant_id AND u.id = t.user_id AND u.status <> 'suspended'
RETURNING t.user_id, t.purpose;

-- name: ExtendSession :exec
UPDATE user_sessions SET expires_at = @expires_at WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetCompanySignIn :one
SELECT provider, directory, client_id, client_secret_ciphertext, updated_at FROM company_sign_in WHERE tenant_id = @tenant_id;

-- name: SaveCompanySignIn :exec
INSERT INTO company_sign_in (tenant_id, provider, directory, client_id, client_secret_ciphertext)
VALUES (@tenant_id, @provider, @directory, @client_id, @client_secret_ciphertext)
ON CONFLICT (tenant_id) DO UPDATE SET provider = excluded.provider, directory = excluded.directory,
    client_id = excluded.client_id, client_secret_ciphertext = excluded.client_secret_ciphertext;

-- name: DeleteCompanySignIn :execrows
DELETE FROM company_sign_in WHERE tenant_id = @tenant_id;

-- name: FindCompanyAccount :one
SELECT user_id FROM user_identities
WHERE tenant_id = @tenant_id AND identity_type = 'oidc' AND issuer = @issuer AND value = @subject;

-- name: LinkCompanyAccount :execrows
INSERT INTO user_identities (tenant_id, user_id, identity_type, issuer, value, verified_at)
VALUES (@tenant_id, @user_id, 'oidc', @issuer, @subject, @now::timestamptz)
ON CONFLICT DO NOTHING;

-- name: ForgetCompanyAccounts :execrows
DELETE FROM user_identities WHERE tenant_id = @tenant_id AND user_id = @user_id AND identity_type = 'oidc';

-- name: LockAccount :one
SELECT u.id, u.status, u.locked_until, coalesce(e.status = 'active', true)::boolean AS employee_active
FROM users u LEFT JOIN employees e ON e.tenant_id = u.tenant_id AND e.id = u.employee_id
WHERE u.tenant_id = @tenant_id AND u.id = @id
FOR UPDATE OF u;
