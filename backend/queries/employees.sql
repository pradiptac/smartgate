-- name: ListEmployees :many
-- Without all_employees, only people in the given units. The first location is the main one.
SELECT e.id, e.company_id, c.name AS company_name, e.department_id, d.name AS department_name,
       e.employee_code, e.full_name, e.designation, e.work_email, e.work_mobile,
       e.accepts_visitors, e.status, e.created_at, u.id AS user_id, u.status AS user_status,
       ARRAY(SELECT a.location_id FROM employee_location_assignments a
             WHERE a.tenant_id = e.tenant_id AND a.employee_id = e.id
             ORDER BY a.is_primary DESC, a.created_at, a.location_id)::uuid[] AS location_ids
FROM employees e
JOIN companies c ON c.tenant_id = e.tenant_id AND c.id = e.company_id
LEFT JOIN departments d ON d.tenant_id = e.tenant_id AND d.id = e.department_id
LEFT JOIN users u ON u.tenant_id = e.tenant_id AND u.employee_id = e.id
WHERE e.tenant_id = @tenant_id
  AND (sqlc.narg(id)::uuid IS NULL OR e.id = sqlc.narg(id)::uuid)
  AND (@search::text = ''
       OR strpos(lower(e.full_name), lower(@search::text)) > 0
       OR strpos(e.work_email, lower(@search::text)) > 0
       OR strpos(e.work_mobile, @search::text) > 0
       OR lower(e.employee_code) = lower(@search::text))
  AND (sqlc.narg(status)::text IS NULL OR e.status = sqlc.narg(status)::text)
  AND (sqlc.narg(company_id)::uuid IS NULL OR e.company_id = sqlc.narg(company_id)::uuid)
  AND (sqlc.narg(department_id)::uuid IS NULL OR e.department_id = sqlc.narg(department_id)::uuid)
  AND (sqlc.narg(location_id)::uuid IS NULL OR EXISTS (
        SELECT 1 FROM employee_location_assignments a
        WHERE a.tenant_id = e.tenant_id AND a.employee_id = e.id AND a.location_id = sqlc.narg(location_id)::uuid))
  AND (@all_employees::boolean
       OR e.company_id = ANY (@in_companies::uuid[])
       OR e.department_id = ANY (@in_departments::uuid[])
       OR EXISTS (SELECT 1 FROM employee_location_assignments a
                  WHERE a.tenant_id = e.tenant_id AND a.employee_id = e.id AND a.location_id = ANY (@in_locations::uuid[])))
  AND (sqlc.narg(after_name)::text IS NULL
       OR (lower(e.full_name), e.id) > (lower(sqlc.narg(after_name)::text), sqlc.narg(after_id)::uuid))
ORDER BY lower(e.full_name), e.id
LIMIT @page_size;

-- name: LockEmployee :one
SELECT id FROM employees WHERE tenant_id = @tenant_id AND id = @id FOR NO KEY UPDATE;

-- name: UpdateEmployee :exec
UPDATE employees
SET company_id = @company_id, department_id = @department_id, employee_code = @employee_code, full_name = @full_name,
    designation = @designation, work_email = @work_email, work_mobile = @work_mobile, accepts_visitors = @accepts_visitors
WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetEmployeeStatus :exec
UPDATE employees SET status = @status WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteEmployeeLocations :exec
DELETE FROM employee_location_assignments WHERE tenant_id = @tenant_id AND employee_id = @employee_id;

-- name: InsertEmployeeLocations :exec
-- The first location is the main one.
INSERT INTO employee_location_assignments (tenant_id, employee_id, location_id, is_primary)
SELECT @tenant_id::uuid, @employee_id::uuid, l.id, l.position = 1
FROM unnest(@location_ids::uuid[]) WITH ORDINALITY AS l (id, position);

-- name: FindExistingEmployees :many
-- Which codes and addresses of an import are taken.
SELECT company_id, coalesce(lower(employee_code), '')::text AS employee_code, coalesce(work_email, '')::text AS work_email FROM employees
WHERE tenant_id = @tenant_id AND (lower(employee_code) = ANY (@codes::text[]) OR work_email = ANY (@emails::text[]));

-- name: FindTakenIdentities :many
SELECT identity_type, value FROM user_identities
WHERE tenant_id = @tenant_id AND identity_type IN ('email', 'mobile') AND value = ANY (@contacts::text[]);

-- name: ListUserIdentities :many
SELECT identity_type, value FROM user_identities
WHERE tenant_id = @tenant_id AND user_id = @user_id AND identity_type IN ('email', 'mobile')
ORDER BY identity_type;

-- name: UpdateUserIdentity :exec
UPDATE user_identities SET value = @value, verified_at = now()
WHERE tenant_id = @tenant_id AND user_id = @user_id AND identity_type = @identity_type;

-- name: SetUserName :exec
UPDATE users SET display_name = @display_name WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetRoleIDByKey :one
SELECT id FROM roles WHERE tenant_id = @tenant_id AND key = @key;

-- name: SearchMeetingPersons :many
-- For visitors: matches the start of any word of a name, and shows no contact details.
SELECT e.id, e.full_name, e.designation, d.name AS department_name
FROM employees e LEFT JOIN departments d ON d.tenant_id = e.tenant_id AND d.id = e.department_id
WHERE e.tenant_id = @tenant_id AND e.status = 'active' AND e.accepts_visitors
  AND strpos(' ' || lower(e.full_name), ' ' || lower(@search::text)) > 0
  AND (sqlc.narg(location_id)::uuid IS NULL OR EXISTS (
        SELECT 1 FROM employee_location_assignments a
        WHERE a.tenant_id = e.tenant_id AND a.employee_id = e.id AND a.location_id = sqlc.narg(location_id)::uuid))
ORDER BY lower(e.full_name), e.id
LIMIT @page_size;
