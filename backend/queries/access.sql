-- name: ListUserGrants :many
SELECT ur.id AS user_role_id, r.id AS role_id, r.key, r.name, r.requires_mfa, ur.scope_mode,
       coalesce(array_agg(rp.permission_key ORDER BY rp.permission_key)
                FILTER (WHERE rp.permission_key IS NOT NULL), '{}')::text[] AS permissions
FROM user_roles ur
JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
LEFT JOIN role_permissions rp ON rp.tenant_id = r.tenant_id AND rp.role_id = r.id
WHERE ur.tenant_id = @tenant_id AND ur.user_id = @user_id
GROUP BY ur.id, r.id
ORDER BY r.key;

-- name: ListUserScopes :many
-- Each scope with the units that contain it, so it can be compared with other scopes.
SELECT rs.user_role_id, rs.company_id, rs.location_id, rs.department_id, rs.gate_id,
       coalesce(l.id, '00000000-0000-0000-0000-000000000000')::uuid AS within_location_id,
       coalesce(rs.company_id, l.company_id, d.company_id)::uuid AS within_company_id
FROM role_scopes rs
JOIN user_roles ur ON ur.tenant_id = rs.tenant_id AND ur.id = rs.user_role_id
LEFT JOIN gates g ON g.tenant_id = rs.tenant_id AND g.id = rs.gate_id
LEFT JOIN locations l ON l.tenant_id = rs.tenant_id AND l.id = coalesce(rs.location_id, g.location_id)
LEFT JOIN departments d ON d.tenant_id = rs.tenant_id AND d.id = rs.department_id
WHERE rs.tenant_id = @tenant_id AND ur.user_id = @user_id;

-- name: GetCompanyResource :one
SELECT id AS company_id FROM companies WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetLocationResource :one
SELECT id AS location_id, company_id FROM locations WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetDepartmentResource :one
SELECT id AS department_id, company_id FROM departments WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetGateResource :one
SELECT g.id AS gate_id, g.location_id, l.company_id, g.is_active
FROM gates g JOIN locations l ON l.tenant_id = g.tenant_id AND l.id = g.location_id
WHERE g.tenant_id = @tenant_id AND g.id = @id;

-- name: ListPermissions :many
SELECT key, description FROM permissions ORDER BY key;

-- name: ListRoles :many
SELECT r.id, r.key, r.name, r.description, r.is_system, r.requires_mfa,
       coalesce(array_agg(rp.permission_key ORDER BY rp.permission_key)
                FILTER (WHERE rp.permission_key IS NOT NULL), '{}')::text[] AS permissions,
       (SELECT count(*) FROM user_roles ur WHERE ur.tenant_id = r.tenant_id AND ur.role_id = r.id) AS user_count
FROM roles r
LEFT JOIN role_permissions rp ON rp.tenant_id = r.tenant_id AND rp.role_id = r.id
WHERE r.tenant_id = @tenant_id
GROUP BY r.id
ORDER BY r.is_system DESC, r.name;

-- name: LockRole :one
SELECT id, key, name, description, is_system, requires_mfa FROM roles
WHERE tenant_id = @tenant_id AND id = @id
FOR UPDATE;

-- name: ListRolePermissions :many
SELECT permission_key FROM role_permissions WHERE tenant_id = @tenant_id AND role_id = @role_id ORDER BY permission_key;

-- name: InsertRole :one
INSERT INTO roles (tenant_id, key, name, description, is_system, requires_mfa)
VALUES (@tenant_id, @key, @name, @description, @is_system, @requires_mfa)
RETURNING id;

-- name: UpdateRole :exec
UPDATE roles SET name = @name, description = @description, requires_mfa = @requires_mfa
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteRole :exec
DELETE FROM roles WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountRoleUsers :one
SELECT count(*) FROM user_roles WHERE tenant_id = @tenant_id AND role_id = @role_id;

-- name: DeleteRolePermissions :exec
DELETE FROM role_permissions WHERE tenant_id = @tenant_id AND role_id = @role_id;

-- name: InsertRolePermissions :exec
INSERT INTO role_permissions (tenant_id, role_id, permission_key)
SELECT @tenant_id::uuid, @role_id::uuid, unnest(@permissions::text[]);

-- name: ListUsers :many
SELECT u.id, u.display_name, u.status, u.employee_id, u.last_login_at, u.created_at,
       coalesce((SELECT array_agg(r.key ORDER BY r.key) FROM user_roles ur
                 JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
                 WHERE ur.tenant_id = u.tenant_id AND ur.user_id = u.id), '{}')::text[] AS role_keys,
       EXISTS (SELECT 1 FROM mfa_factors f WHERE f.tenant_id = u.tenant_id AND f.user_id = u.id
               AND f.confirmed_at IS NOT NULL) AS has_mfa
FROM users u
WHERE u.tenant_id = @tenant_id
  AND (@search::text = '' OR strpos(lower(u.display_name), lower(@search::text)) > 0)
  AND (sqlc.narg(after_name)::text IS NULL
       OR (lower(u.display_name), u.id) > (lower(sqlc.narg(after_name)::text), sqlc.narg(after_id)::uuid))
ORDER BY lower(u.display_name), u.id
LIMIT @page_size;

-- name: GetUser :one
SELECT u.id, u.display_name, u.status, u.employee_id,
       EXISTS (SELECT 1 FROM mfa_factors f WHERE f.tenant_id = u.tenant_id AND f.user_id = u.id
               AND f.confirmed_at IS NOT NULL) AS has_mfa,
       EXISTS (SELECT 1 FROM user_identities i WHERE i.tenant_id = u.tenant_id AND i.user_id = u.id
               AND i.identity_type = 'oidc') AS has_company_account
FROM users u WHERE u.tenant_id = @tenant_id AND u.id = @id;

-- name: LockUser :one
SELECT id, display_name, status, employee_id FROM users
WHERE tenant_id = @tenant_id AND id = @id
FOR UPDATE;

-- name: SetUserStatus :exec
UPDATE users SET status = @status WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteUserRoles :exec
DELETE FROM user_roles WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: InsertUserRole :one
INSERT INTO user_roles (tenant_id, user_id, role_id, scope_mode, assigned_by)
VALUES (@tenant_id, @user_id, @role_id, @scope_mode, @assigned_by)
RETURNING id;

-- name: InsertRoleScope :exec
INSERT INTO role_scopes (tenant_id, user_role_id, company_id, location_id, department_id, gate_id)
VALUES (@tenant_id, @user_role_id, @company_id, @location_id, @department_id, @gate_id);
