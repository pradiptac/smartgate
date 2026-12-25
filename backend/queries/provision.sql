-- name: InsertTenant :one
INSERT INTO tenants (slug, name, timezone, deployment_mode) VALUES (@slug, @name, @timezone, @deployment_mode) RETURNING id;

-- name: InsertTenantSettings :exec
INSERT INTO tenant_settings (tenant_id) VALUES (@tenant_id);

-- name: InsertCompany :one
INSERT INTO companies (tenant_id, name, legal_name) VALUES (@tenant_id, @name, @legal_name) RETURNING id;

-- name: InsertLocation :one
INSERT INTO locations (tenant_id, company_id, name, code, timezone, address)
VALUES (@tenant_id, @company_id, @name, @code, @timezone, @address) RETURNING id;

-- name: InsertReceptionDesk :one
INSERT INTO reception_desks (tenant_id, location_id, name) VALUES (@tenant_id, @location_id, @name) RETURNING id;

-- name: InsertGate :one
INSERT INTO gates (tenant_id, location_id, name, gate_type) VALUES (@tenant_id, @location_id, @name, @gate_type) RETURNING id;

-- name: InsertUser :one
INSERT INTO users (tenant_id, display_name, status, password_hash, employee_id)
VALUES (@tenant_id, @display_name, @status, @password_hash, @employee_id) RETURNING id;

-- name: InsertEmployee :one
INSERT INTO employees (tenant_id, company_id, department_id, employee_code, full_name, designation, work_email, work_mobile, accepts_visitors)
VALUES (@tenant_id, @company_id, @department_id, @employee_code, @full_name, @designation, @work_email, @work_mobile, @accepts_visitors) RETURNING id;

-- name: InsertUserIdentity :exec
INSERT INTO user_identities (tenant_id, user_id, identity_type, value, verified_at)
VALUES (@tenant_id, @user_id, @identity_type, @value, now());

-- name: InsertPlatformAuditLog :exec
INSERT INTO platform_audit_logs (actor, action, affected_tenant, details) VALUES (@actor, @action, @affected_tenant, @details);
