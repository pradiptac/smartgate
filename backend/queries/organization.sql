-- The structure of an organization is small and changes rarely, so whoever changes it takes
-- one lock for the tenant, and whoever relies on it shares that lock. A unit then cannot be
-- deactivated while something is being added to it.

-- name: LockOrganization :exec
SELECT pg_advisory_xact_lock(hashtextextended('organization:' || (@tenant_id::uuid)::text, 0));

-- name: ShareOrganization :exec
SELECT pg_advisory_xact_lock_shared(hashtextextended('organization:' || (@tenant_id::uuid)::text, 0));

-- name: ListCompanies :many
SELECT id, name, legal_name, status FROM companies
WHERE tenant_id = @tenant_id AND (sqlc.narg(id)::uuid IS NULL OR id = sqlc.narg(id)::uuid)
ORDER BY lower(name);

-- name: UpdateCompany :exec
UPDATE companies SET name = @name, legal_name = @legal_name, status = @status
WHERE tenant_id = @tenant_id AND id = @id;

-- name: CompanyInUse :one
SELECT (EXISTS (SELECT 1 FROM locations l WHERE l.tenant_id = @tenant_id AND l.company_id = @id AND l.status = 'active')
    OR EXISTS (SELECT 1 FROM departments d WHERE d.tenant_id = @tenant_id AND d.company_id = @id AND d.status = 'active')
    OR EXISTS (SELECT 1 FROM employees e WHERE e.tenant_id = @tenant_id AND e.company_id = @id AND e.status <> 'inactive'))::boolean;

-- name: ListLocations :many
SELECT id, company_id, name, code, timezone, address, status FROM locations
WHERE tenant_id = @tenant_id AND (sqlc.narg(id)::uuid IS NULL OR id = sqlc.narg(id)::uuid)
ORDER BY lower(name), id;

-- name: UpdateLocation :exec
UPDATE locations SET name = @name, code = @code, timezone = @timezone, address = @address, status = @status
WHERE tenant_id = @tenant_id AND id = @id;

-- name: LocationInUse :one
SELECT (EXISTS (SELECT 1 FROM buildings b WHERE b.tenant_id = @tenant_id AND b.location_id = @id AND b.status = 'active')
    OR EXISTS (SELECT 1 FROM employee_location_assignments a
               JOIN employees e ON e.tenant_id = a.tenant_id AND e.id = a.employee_id
               WHERE a.tenant_id = @tenant_id AND a.location_id = @id AND e.status <> 'inactive')
    OR EXISTS (SELECT 1 FROM visitor_bookings v
               WHERE v.tenant_id = @tenant_id AND v.location_id = @id AND v.status IN ('pending_approval', 'approved')))::boolean;

-- name: ListBuildings :many
SELECT b.id, b.location_id, l.company_id, b.name, b.status
FROM buildings b JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
WHERE b.tenant_id = @tenant_id AND (sqlc.narg(id)::uuid IS NULL OR b.id = sqlc.narg(id)::uuid)
ORDER BY lower(b.name), b.id;

-- name: InsertBuilding :one
INSERT INTO buildings (tenant_id, location_id, name) VALUES (@tenant_id, @location_id, @name) RETURNING id;

-- name: UpdateBuilding :exec
UPDATE buildings SET name = @name, status = @status WHERE tenant_id = @tenant_id AND id = @id;

-- name: BuildingInUse :one
SELECT (EXISTS (SELECT 1 FROM floors f WHERE f.tenant_id = @tenant_id AND f.building_id = @id AND f.status = 'active'))::boolean;

-- name: ListFloors :many
SELECT f.id, f.building_id, b.location_id, l.company_id, f.name, f.level, f.status
FROM floors f
JOIN buildings b ON b.tenant_id = f.tenant_id AND b.id = f.building_id
JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
WHERE f.tenant_id = @tenant_id AND (sqlc.narg(id)::uuid IS NULL OR f.id = sqlc.narg(id)::uuid)
ORDER BY f.level, lower(f.name), f.id;

-- name: InsertFloor :one
INSERT INTO floors (tenant_id, building_id, name, level) VALUES (@tenant_id, @building_id, @name, @level) RETURNING id;

-- name: UpdateFloor :exec
UPDATE floors SET name = @name, level = @level, status = @status WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListDepartments :many
SELECT id, company_id, name, code, status FROM departments
WHERE tenant_id = @tenant_id AND (sqlc.narg(id)::uuid IS NULL OR id = sqlc.narg(id)::uuid)
ORDER BY lower(name), id;

-- name: InsertDepartment :one
INSERT INTO departments (tenant_id, company_id, name, code) VALUES (@tenant_id, @company_id, @name, @code) RETURNING id;

-- name: UpdateDepartment :exec
UPDATE departments SET name = @name, code = @code, status = @status WHERE tenant_id = @tenant_id AND id = @id;

-- name: DepartmentInUse :one
SELECT (EXISTS (SELECT 1 FROM employees e WHERE e.tenant_id = @tenant_id AND e.department_id = @id::uuid AND e.status <> 'inactive'))::boolean;

-- name: ListPublicLocations :many
-- What a visitor may see: no codes and nothing about the company behind it.
SELECT id, name, timezone, address FROM locations
WHERE tenant_id = @tenant_id AND status = 'active'
ORDER BY lower(name), id;

-- name: ListGates :many
SELECT g.id, g.location_id, l.company_id, g.name, g.gate_type, g.is_active
FROM gates g JOIN locations l ON l.tenant_id = g.tenant_id AND l.id = g.location_id
WHERE g.tenant_id = @tenant_id AND (sqlc.narg(id)::uuid IS NULL OR g.id = sqlc.narg(id)::uuid)
ORDER BY lower(g.name), g.id;

-- name: UpdateGate :exec
UPDATE gates SET name = @name, gate_type = @gate_type, is_active = @is_active WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListCategories :many
SELECT id, name, requires_document, is_active FROM visitor_categories
WHERE tenant_id = @tenant_id AND (sqlc.narg(id)::uuid IS NULL OR id = sqlc.narg(id)::uuid)
ORDER BY lower(name), id;

-- name: InsertCategory :one
INSERT INTO visitor_categories (tenant_id, name, requires_document) VALUES (@tenant_id, @name, @requires_document) RETURNING id;

-- name: UpdateCategory :exec
UPDATE visitor_categories SET name = @name, requires_document = @requires_document, is_active = @is_active
WHERE tenant_id = @tenant_id AND id = @id;
