-- name: ListPeopleWithoutPass :many
-- Who on a booking still needs a pass. Whoever has come in already does not, and nobody
-- who is blocked gets one.
SELECT bv.id FROM booking_visitors bv
WHERE bv.tenant_id = @tenant_id AND bv.booking_id = @booking_id
  AND NOT EXISTS (SELECT 1 FROM visitor_passes p WHERE p.tenant_id = bv.tenant_id AND p.booking_visitor_id = bv.id AND p.status = 'active')
  AND NOT EXISTS (SELECT 1 FROM visit_sessions s WHERE s.tenant_id = bv.tenant_id AND s.booking_visitor_id = bv.id)
  AND app.visitor_restriction(bv.tenant_id, bv.visitor_id, @now::timestamptz) IS DISTINCT FROM 'blocked'
ORDER BY bv.is_primary DESC, bv.created_at, bv.id;

-- name: InsertPass :one
-- The booking, the tenant's rules and its default design decide everything but the token.
INSERT INTO visitor_passes (id, tenant_id, booking_id, booking_visitor_id, template_version_id, pass_number, token_hash, valid_from, valid_until, created_at)
SELECT @id, b.tenant_id, b.id, @booking_visitor_id::uuid,
       (SELECT v.id FROM pass_templates t JOIN pass_template_versions v ON v.tenant_id = t.tenant_id AND v.template_id = t.id
        WHERE t.tenant_id = b.tenant_id AND t.is_default ORDER BY v.version DESC LIMIT 1),
       @pass_number, @token_hash::bytea,
       b.scheduled_start - make_interval(mins => s.pass_early_entry_minutes),
       b.scheduled_end + make_interval(mins => s.pass_grace_minutes), @now::timestamptz
FROM visitor_bookings b JOIN tenant_settings s ON s.tenant_id = b.tenant_id
WHERE b.tenant_id = @tenant_id AND b.id = @booking_id
RETURNING valid_from, valid_until;

-- name: InsertPassHistory :exec
INSERT INTO pass_issuance_history (tenant_id, pass_id, action, replaces_pass_id, actor_user_id, reason, created_at)
VALUES (@tenant_id, @pass_id, @action, @replaces_pass_id, @actor_user_id, @reason, @now::timestamptz);

-- name: RevokePasses :many
-- Withdraws the active passes of a booking, or of one person on it.
UPDATE visitor_passes SET status = 'revoked', revoked_at = @now::timestamptz, revoked_by = @revoked_by, revoke_cause = @cause::text, revoke_reason = @reason
WHERE tenant_id = @tenant_id AND booking_id = @booking_id AND status = 'active'
  AND (sqlc.narg(booking_visitor_id)::uuid IS NULL OR booking_visitor_id = sqlc.narg(booking_visitor_id)::uuid)
RETURNING id;

-- name: ExpirePasses :many
UPDATE visitor_passes SET status = 'expired'
WHERE tenant_id = @tenant_id AND booking_id = @booking_id AND status = 'active'
RETURNING id;

-- name: ConsumePass :execrows
-- Uses a pass for its one entry. Of several attempts at the same moment, one changes the row.
UPDATE visitor_passes SET status = 'consumed'
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active' AND valid_from <= @now::timestamptz AND valid_until > @now::timestamptz;

-- name: FindPassBooking :one
SELECT p.booking_id, p.booking_visitor_id FROM visitor_passes p WHERE p.tenant_id = @tenant_id AND p.id = @id;

-- name: ReadPasses :many
-- Passes with everything that is shown or printed with them, by one of four keys.
SELECT p.id, p.booking_id, p.booking_visitor_id, p.pass_number, p.status, p.valid_from, p.valid_until, p.revoke_cause, p.template_version_id,
       b.status AS booking_status, b.scheduled_start, b.scheduled_end, b.purpose, bv.identity_review_status, bv.is_primary, bv.visitor_id,
       v.full_name, o.name AS organization, e.full_name AS host_name, d.name AS department, c.name AS category,
       l.name AS location_name, l.address, l.timezone, t.name AS tenant_name, t.slug AS tenant_slug, t.status AS tenant_status,
       s.brand_color, tv.layout, ph.object_key AS photo_key, b.location_id,
       vs.id AS visit_id, vs.checked_in_at, vs.checked_out_at AS left_at
FROM visitor_passes p
JOIN visitor_bookings b ON b.tenant_id = p.tenant_id AND b.id = p.booking_id
JOIN booking_visitors bv ON bv.tenant_id = p.tenant_id AND bv.id = p.booking_visitor_id
JOIN visitors v ON v.tenant_id = bv.tenant_id AND v.id = bv.visitor_id
JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
JOIN tenants t ON t.id = p.tenant_id
JOIN tenant_settings s ON s.tenant_id = p.tenant_id
LEFT JOIN visitor_organizations o ON o.tenant_id = v.tenant_id AND o.id = v.organization_id
LEFT JOIN departments d ON d.tenant_id = e.tenant_id AND d.id = e.department_id
LEFT JOIN visitor_categories c ON c.tenant_id = b.tenant_id AND c.id = b.category_id
LEFT JOIN visitor_photos ph ON ph.tenant_id = v.tenant_id AND ph.visitor_id = v.id AND ph.is_current
LEFT JOIN pass_template_versions tv ON tv.tenant_id = p.tenant_id AND tv.id = p.template_version_id
LEFT JOIN visit_sessions vs ON vs.tenant_id = p.tenant_id AND vs.pass_id = p.id
WHERE p.tenant_id = @tenant_id
  AND (p.token_hash = sqlc.narg(token_hash)::bytea
       OR p.id = sqlc.narg(id)::uuid
       OR p.pass_number = sqlc.narg(pass_number)::text
       OR p.booking_id = sqlc.narg(booking_id)::uuid AND p.status = 'active')
ORDER BY bv.is_primary DESC, bv.created_at, bv.id;

-- name: ListPeoplePasses :many
-- Everybody on a booking with their newest pass.
SELECT bv.id, bv.visitor_id, v.full_name, bv.is_primary, bv.identity_review_status,
       p.id AS pass_id, p.pass_number, p.status AS pass_status, p.valid_from, p.valid_until, p.revoke_cause, p.revoke_reason,
       vs.checked_in_at, vs.checked_out_at AS left_at
FROM booking_visitors bv
JOIN visitors v ON v.tenant_id = bv.tenant_id AND v.id = bv.visitor_id
LEFT JOIN visitor_passes p ON p.tenant_id = bv.tenant_id AND p.id = (
    SELECT x.id FROM visitor_passes x WHERE x.tenant_id = bv.tenant_id AND x.booking_visitor_id = bv.id
    ORDER BY (x.status = 'active') DESC, x.created_at DESC, x.id LIMIT 1)
LEFT JOIN visit_sessions vs ON vs.tenant_id = bv.tenant_id AND vs.booking_visitor_id = bv.id
WHERE bv.tenant_id = @tenant_id AND bv.booking_id = @booking_id
ORDER BY bv.is_primary DESC, bv.created_at, bv.id;

-- name: ListPassHistory :many
SELECT h.action, p.booking_visitor_id, p.pass_number, h.reason, e.full_name AS actor_name, h.created_at
FROM pass_issuance_history h
JOIN visitor_passes p ON p.tenant_id = h.tenant_id AND p.id = h.pass_id
LEFT JOIN users u ON u.tenant_id = h.tenant_id AND u.id = h.actor_user_id
LEFT JOIN employees e ON e.tenant_id = u.tenant_id AND e.id = u.employee_id
WHERE h.tenant_id = @tenant_id AND p.booking_id = @booking_id
ORDER BY h.position;

-- name: ListPasses :many
SELECT p.id, p.booking_id, p.pass_number, p.status, p.valid_from, p.valid_until, p.revoke_cause, v.full_name, bv.identity_review_status,
       b.status AS booking_status, l.name AS location_name, l.timezone, e.full_name AS host_name, vs.checked_out_at AS left_at
FROM visitor_passes p
JOIN visitor_bookings b ON b.tenant_id = p.tenant_id AND b.id = p.booking_id
JOIN booking_visitors bv ON bv.tenant_id = p.tenant_id AND bv.id = p.booking_visitor_id
JOIN visitors v ON v.tenant_id = bv.tenant_id AND v.id = bv.visitor_id
JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
LEFT JOIN visit_sessions vs ON vs.tenant_id = p.tenant_id AND vs.pass_id = p.id
WHERE p.tenant_id = @tenant_id
  AND (@everywhere::boolean OR b.location_id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
  AND (@search::text = '' OR strpos(lower(v.full_name), lower(@search)) > 0 OR strpos(p.pass_number, upper(@search)) > 0)
  AND (@status::text = '' OR @status = CASE WHEN p.status = 'active' AND p.valid_until <= @now::timestamptz THEN 'expired' ELSE p.status END)
  AND (sqlc.narg(before_time)::timestamptz IS NULL OR (p.valid_from, p.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY p.valid_from DESC, p.id DESC
LIMIT @page_size;

-- name: GetPassPolicy :one
SELECT pass_early_entry_minutes, pass_grace_minutes, delayed_checkout_minutes FROM tenant_settings WHERE tenant_id = @tenant_id;

-- name: LockPassPolicy :one
SELECT pass_early_entry_minutes, pass_grace_minutes, delayed_checkout_minutes FROM tenant_settings WHERE tenant_id = @tenant_id FOR UPDATE;

-- name: UpdatePassPolicy :exec
UPDATE tenant_settings SET pass_early_entry_minutes = @pass_early_entry_minutes, pass_grace_minutes = @pass_grace_minutes,
    delayed_checkout_minutes = @delayed_checkout_minutes
WHERE tenant_id = @tenant_id;

-- name: ListPassTemplates :many
SELECT t.id, t.name, t.is_default, v.version, v.layout, v.created_at AS changed_at
FROM pass_templates t
JOIN LATERAL (
    SELECT x.version, x.layout, x.created_at FROM pass_template_versions x
    WHERE x.tenant_id = t.tenant_id AND x.template_id = t.id ORDER BY x.version DESC LIMIT 1) v ON true
WHERE t.tenant_id = @tenant_id AND (t.is_active OR t.id = sqlc.narg(id)::uuid)
ORDER BY t.is_default DESC, lower(t.name), t.id;

-- name: LockPassTemplates :many
-- One change to the designs of a tenant at a time, because one of them is the default.
SELECT id, name, is_default, is_active FROM pass_templates WHERE tenant_id = @tenant_id ORDER BY id FOR UPDATE;

-- name: InsertPassTemplate :one
INSERT INTO pass_templates (tenant_id, name) VALUES (@tenant_id, @name) RETURNING id;

-- name: InsertPassTemplateVersion :one
INSERT INTO pass_template_versions (tenant_id, template_id, version, layout, created_by, created_at)
SELECT @tenant_id, @template_id, coalesce(max(v.version), 0) + 1, @layout::jsonb, @created_by, @now::timestamptz
FROM pass_template_versions v WHERE v.tenant_id = @tenant_id AND v.template_id = @template_id
RETURNING version;

-- name: ClearDefaultPassTemplate :exec
UPDATE pass_templates SET is_default = false WHERE tenant_id = @tenant_id AND is_default AND id <> @except;

-- name: UpdatePassTemplate :exec
UPDATE pass_templates SET name = @name, is_default = @is_default, is_active = @is_active WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetBookingPlace :one
SELECT b.status, b.scheduled_end, b.location_id, l.company_id
FROM visitor_bookings b JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
WHERE b.tenant_id = @tenant_id AND b.id = @id;
