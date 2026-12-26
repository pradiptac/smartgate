-- name: UpsertVisitorOrganization :one
-- The first spelling stays, because other visitors use it too.
INSERT INTO visitor_organizations (tenant_id, name) VALUES (@tenant_id, @name)
ON CONFLICT (tenant_id, lower(name)) DO UPDATE SET name = visitor_organizations.name
RETURNING id;

-- name: InsertVisitor :one
INSERT INTO visitors (tenant_id, organization_id, location_id, full_name, retention_until)
SELECT @tenant_id, @organization_id, @location_id, @full_name, @now::timestamptz + make_interval(days => s.visitor_retention_days)
FROM tenant_settings s WHERE s.tenant_id = @tenant_id
RETURNING id;

-- name: UpdateVisitor :exec
UPDATE visitors SET full_name = @full_name, organization_id = @organization_id WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockVisitor :one
SELECT id FROM visitors WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: InsertVisitorContact :exec
INSERT INTO visitor_contacts (id, tenant_id, visitor_id, contact_type, encrypted_value, lookup_hmac, is_primary)
VALUES (@id, @tenant_id, @visitor_id, @contact_type, @encrypted_value, @lookup_hmac, @is_primary);

-- name: DeleteVisitorContact :exec
DELETE FROM visitor_contacts WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetPrimaryContact :exec
UPDATE visitor_contacts SET is_primary = @is_primary WHERE tenant_id = @tenant_id AND id = @id;

-- name: VerifyVisitorContact :exec
UPDATE visitor_contacts SET verified_at = @now::timestamptz WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListVisitorContacts :many
SELECT id, visitor_id, contact_type, encrypted_value, lookup_hmac, verified_at, is_primary
FROM visitor_contacts WHERE tenant_id = @tenant_id AND visitor_id = ANY (@visitor_ids::uuid[])
ORDER BY is_primary DESC, contact_type;

-- name: ListVisitors :many
-- Without everywhere, only visitors registered at the given places or with a booking there.
-- A contact is found by its hash, so it must match as a whole.
SELECT v.id, v.full_name, o.name AS organization, v.location_id, l.name AS location_name, l.company_id,
       v.created_at, p.object_key AS photo_key, coalesce(app.visitor_restriction(v.tenant_id, v.id, @now::timestamptz), '')::text AS restriction
FROM visitors v
LEFT JOIN visitor_organizations o ON o.tenant_id = v.tenant_id AND o.id = v.organization_id
LEFT JOIN locations l ON l.tenant_id = v.tenant_id AND l.id = v.location_id
LEFT JOIN visitor_photos p ON p.tenant_id = v.tenant_id AND p.visitor_id = v.id AND p.is_current
WHERE v.tenant_id = @tenant_id AND v.status = 'active'
  AND (sqlc.narg(id)::uuid IS NULL OR v.id = sqlc.narg(id)::uuid)
  AND (@search::text = '' OR strpos(lower(v.full_name), lower(@search::text)) > 0
       OR strpos(lower(o.name), lower(@search::text)) > 0)
  AND (sqlc.narg(contact_hmac)::bytea IS NULL OR EXISTS (
        SELECT 1 FROM visitor_contacts c
        WHERE c.tenant_id = v.tenant_id AND c.visitor_id = v.id AND c.lookup_hmac = sqlc.narg(contact_hmac)::bytea))
  AND (@everywhere::boolean OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]) OR EXISTS (
        SELECT 1 FROM booking_visitors bv
        JOIN visitor_bookings b ON b.tenant_id = bv.tenant_id AND b.id = bv.booking_id
        JOIN locations bl ON bl.tenant_id = b.tenant_id AND bl.id = b.location_id
        WHERE bv.tenant_id = v.tenant_id AND bv.visitor_id = v.id
          AND (bl.id = ANY (@in_locations::uuid[]) OR bl.company_id = ANY (@in_companies::uuid[]))))
  AND (sqlc.narg(after_name)::text IS NULL
       OR (lower(v.full_name), v.id) > (lower(sqlc.narg(after_name)::text), sqlc.narg(after_id)::uuid))
ORDER BY lower(v.full_name), v.id
LIMIT @page_size;

-- name: MatchVisitors :many
-- People who may be the same person. Somebody has to look and decide.
SELECT m.id, m.same_mobile, m.same_email, m.same_name FROM (
    SELECT v.id, v.full_name, lower(v.full_name) = lower(@full_name::text) AS same_name,
           EXISTS (SELECT 1 FROM visitor_contacts c WHERE c.tenant_id = v.tenant_id AND c.visitor_id = v.id
                   AND c.contact_type = 'mobile' AND c.lookup_hmac = sqlc.narg(mobile_hmac)::bytea) AS same_mobile,
           EXISTS (SELECT 1 FROM visitor_contacts c WHERE c.tenant_id = v.tenant_id AND c.visitor_id = v.id
                   AND c.contact_type = 'email' AND c.lookup_hmac = sqlc.narg(email_hmac)::bytea) AS same_email
    FROM visitors v
    LEFT JOIN locations l ON l.tenant_id = v.tenant_id AND l.id = v.location_id
    WHERE v.tenant_id = @tenant_id AND v.status = 'active'
      AND (@everywhere::boolean OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]) OR EXISTS (
            SELECT 1 FROM booking_visitors bv
            JOIN visitor_bookings b ON b.tenant_id = bv.tenant_id AND b.id = bv.booking_id
            JOIN locations bl ON bl.tenant_id = b.tenant_id AND bl.id = b.location_id
            WHERE bv.tenant_id = v.tenant_id AND bv.visitor_id = v.id
              AND (bl.id = ANY (@in_locations::uuid[]) OR bl.company_id = ANY (@in_companies::uuid[]))))
) m
WHERE m.same_mobile OR m.same_email OR m.same_name
ORDER BY (m.same_mobile OR m.same_email) DESC, m.same_name DESC, lower(m.full_name), m.id
LIMIT @page_size;

-- name: TakeCurrentPhoto :many
DELETE FROM visitor_photos WHERE tenant_id = @tenant_id AND visitor_id = @visitor_id RETURNING object_key;

-- name: InsertVisitorPhoto :exec
INSERT INTO visitor_photos (id, tenant_id, visitor_id, object_key, mime_type, checksum_sha256, captured_by, file_size_bytes)
VALUES (@id, @tenant_id, @visitor_id, @object_key, 'image/jpeg', @checksum_sha256, @captured_by, @file_size_bytes);

-- name: GetVisitorPolicy :one
SELECT reception_contact_required, document_retention_days, visitor_retention_days
FROM tenant_settings WHERE tenant_id = @tenant_id;

-- name: LockVisitorPolicy :one
SELECT reception_contact_required, document_retention_days, visitor_retention_days
FROM tenant_settings WHERE tenant_id = @tenant_id FOR UPDATE;

-- name: UpdateVisitorPolicy :exec
UPDATE tenant_settings SET reception_contact_required = @reception_contact_required,
    document_retention_days = @document_retention_days, visitor_retention_days = @visitor_retention_days
WHERE tenant_id = @tenant_id;
