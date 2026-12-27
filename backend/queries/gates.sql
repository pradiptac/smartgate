-- name: GetStation :one
-- A gate, and whether the device in use may scan there at this moment.
SELECT g.id, g.name, g.gate_type, (g.is_active AND l.status = 'active')::boolean AS is_open, g.location_id, l.name AS location_name, l.timezone, l.company_id,
       EXISTS (SELECT 1 FROM gate_device_assignments a
               JOIN registered_devices d ON d.tenant_id = a.tenant_id AND d.id = a.device_id AND d.status = 'active'
               WHERE a.tenant_id = g.tenant_id AND a.gate_id = g.id AND a.device_id = sqlc.narg(device_id)::uuid) AS device_allowed
FROM gates g JOIN locations l ON l.tenant_id = g.tenant_id AND l.id = g.location_id
WHERE g.tenant_id = @tenant_id AND g.id = @id;

-- name: ListStations :many
SELECT g.id, g.name, g.gate_type, g.location_id, l.name AS location_name, l.timezone, l.company_id,
       EXISTS (SELECT 1 FROM gate_device_assignments a
               JOIN registered_devices d ON d.tenant_id = a.tenant_id AND d.id = a.device_id AND d.status = 'active'
               WHERE a.tenant_id = g.tenant_id AND a.gate_id = g.id AND a.device_id = sqlc.narg(device_id)::uuid) AS device_allowed
FROM gates g JOIN locations l ON l.tenant_id = g.tenant_id AND l.id = g.location_id
WHERE g.tenant_id = @tenant_id AND g.is_active AND l.status = 'active'
ORDER BY lower(l.name), l.id, lower(g.name), g.id;

-- name: VisitorRestriction :one
SELECT coalesce(app.visitor_restriction(@tenant_id, @visitor_id, @now), '')::text AS restriction;

-- name: HasBlockedVisitor :one
-- Whether somebody on a booking is not allowed in.
SELECT EXISTS (SELECT 1 FROM booking_visitors bv WHERE bv.tenant_id = @tenant_id AND bv.booking_id = @booking_id
               AND app.visitor_restriction(bv.tenant_id, bv.visitor_id, @now) = 'blocked');

-- name: InsertVisit :one
INSERT INTO visit_sessions (tenant_id, booking_id, booking_visitor_id, pass_id, location_id, checked_in_at, checked_in_gate_id)
VALUES (@tenant_id, @booking_id, @booking_visitor_id, @pass_id, @location_id, @now::timestamptz, @gate_id)
RETURNING id;

-- name: EndVisit :execrows
-- Of several attempts at the same moment, one changes the row.
UPDATE visit_sessions SET status = @status, checked_out_at = @now::timestamptz, checked_out_gate_id = @gate_id::uuid, closed_reason = @reason
WHERE tenant_id = @tenant_id AND id = @id AND status = 'inside';

-- name: BookingProgress :one
-- How many people came, are inside, and can still come.
SELECT (SELECT count(*) FROM visit_sessions v WHERE v.tenant_id = @tenant_id AND v.booking_id = @booking_id) AS came,
       (SELECT count(*) FROM visit_sessions v WHERE v.tenant_id = @tenant_id AND v.booking_id = @booking_id AND v.status = 'inside') AS inside,
       (SELECT count(*) FROM visitor_passes p WHERE p.tenant_id = @tenant_id AND p.booking_id = @booking_id AND p.status = 'active') AS awaited;

-- name: InsertGateEvent :one
INSERT INTO gate_events (tenant_id, event_type, direction, decision_code, visit_session_id, booking_id, pass_id, gate_id, operator_user_id,
                         device_id, idempotency_key, reason, occurred_at)
VALUES (@tenant_id, @event_type, @direction, @decision_code, @visit_session_id, @booking_id, @pass_id, @gate_id, @operator_user_id,
        @device_id, @idempotency_key, @reason, @now::timestamptz)
RETURNING id;

-- name: FindGateEvent :one
SELECT event_type, direction, pass_id, gate_id, operator_user_id, visit_session_id, occurred_at FROM gate_events
WHERE tenant_id = @tenant_id AND idempotency_key = @idempotency_key::text;

-- name: FindVisitPass :one
SELECT pass_id FROM visit_sessions WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListInside :many
-- Everybody inside at the given places or, with employee_id, the visitors of one host. There
-- is no limit: a list that leaves somebody out is worse than a long one.
SELECT v.id, v.booking_id, v.checked_in_at, v.location_id, l.name AS location_name, l.timezone, l.company_id, g.name AS gate_name,
       p.full_name, o.name AS organization, e.full_name AS host_name, d.name AS department, b.purpose, b.scheduled_end, vp.pass_number,
       (b.scheduled_end + make_interval(mins => s.delayed_checkout_minutes) <= @now::timestamptz)::boolean AS overdue, ph.object_key AS photo_key
FROM visit_sessions v
JOIN visitor_bookings b ON b.tenant_id = v.tenant_id AND b.id = v.booking_id
JOIN booking_visitors bv ON bv.tenant_id = v.tenant_id AND bv.id = v.booking_visitor_id
JOIN visitors p ON p.tenant_id = bv.tenant_id AND p.id = bv.visitor_id
JOIN visitor_passes vp ON vp.tenant_id = v.tenant_id AND vp.id = v.pass_id
JOIN tenant_settings s ON s.tenant_id = v.tenant_id
JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
JOIN locations l ON l.tenant_id = v.tenant_id AND l.id = v.location_id
JOIN gates g ON g.tenant_id = v.tenant_id AND g.id = v.checked_in_gate_id
LEFT JOIN visitor_organizations o ON o.tenant_id = p.tenant_id AND o.id = p.organization_id
LEFT JOIN departments d ON d.tenant_id = e.tenant_id AND d.id = e.department_id
LEFT JOIN visitor_photos ph ON ph.tenant_id = p.tenant_id AND ph.visitor_id = p.id AND ph.is_current
WHERE v.tenant_id = @tenant_id AND v.status = 'inside'
  AND (@everywhere::boolean OR v.location_id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
  AND (sqlc.narg(location_id)::uuid IS NULL OR v.location_id = sqlc.narg(location_id)::uuid)
  AND (sqlc.narg(employee_id)::uuid IS NULL OR b.employee_id = sqlc.narg(employee_id)::uuid)
ORDER BY lower(p.full_name), v.id;

-- name: ListPlaces :many
SELECT l.id, l.name, l.timezone FROM locations l
WHERE l.tenant_id = @tenant_id
  AND (l.status = 'active' OR EXISTS (SELECT 1 FROM visit_sessions v WHERE v.tenant_id = l.tenant_id AND v.location_id = l.id AND v.status = 'inside'))
  AND (@everywhere::boolean OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
  AND (sqlc.narg(location_id)::uuid IS NULL OR l.id = sqlc.narg(location_id)::uuid)
ORDER BY lower(l.name), l.id;

-- name: ListGateEvents :many
SELECT ev.id, ev.event_type, ev.direction, ev.decision_code, ev.reason, ev.occurred_at, ev.booking_id, ev.gate_id, g.name AS gate_name, l.name AS location_name, l.timezone,
       u.display_name AS operator, d.name AS device_name, p.pass_number, vi.full_name
FROM gate_events ev
JOIN gates g ON g.tenant_id = ev.tenant_id AND g.id = ev.gate_id
JOIN locations l ON l.tenant_id = g.tenant_id AND l.id = g.location_id
JOIN users u ON u.tenant_id = ev.tenant_id AND u.id = ev.operator_user_id
LEFT JOIN registered_devices d ON d.tenant_id = ev.tenant_id AND d.id = ev.device_id
LEFT JOIN visitor_passes p ON p.tenant_id = ev.tenant_id AND p.id = ev.pass_id
LEFT JOIN booking_visitors bv ON bv.tenant_id = p.tenant_id AND bv.id = p.booking_visitor_id
LEFT JOIN visitors vi ON vi.tenant_id = bv.tenant_id AND vi.id = bv.visitor_id
WHERE ev.tenant_id = @tenant_id
  AND (@everywhere::boolean OR g.id = ANY (@in_gates::uuid[]) OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
  AND (sqlc.narg(gate_id)::uuid IS NULL OR ev.gate_id = sqlc.narg(gate_id)::uuid)
  AND (@event_type::text = '' OR ev.event_type = @event_type::text)
  AND (sqlc.narg(before_time)::timestamptz IS NULL OR (ev.occurred_at, ev.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY ev.occurred_at DESC, ev.id DESC
LIMIT @page_size;

-- name: CountToday :one
-- People, not bookings. Today is the day at each location.
WITH here AS (
    SELECT l.id, l.timezone FROM locations l
    WHERE l.tenant_id = @tenant_id AND (@everywhere::boolean OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
      AND (sqlc.narg(location_id)::uuid IS NULL OR l.id = sqlc.narg(location_id)::uuid)
), today AS (
    SELECT bv.id, bv.identity_review_status FROM visitor_bookings b
    JOIN here ON here.id = b.location_id
    JOIN booking_visitors bv ON bv.tenant_id = b.tenant_id AND bv.booking_id = b.id
    WHERE b.tenant_id = @tenant_id AND b.status = 'approved' AND b.scheduled_end > @now::timestamptz
      AND (b.scheduled_start AT TIME ZONE here.timezone)::date <= (@now::timestamptz AT TIME ZONE here.timezone)::date
      AND NOT EXISTS (SELECT 1 FROM visit_sessions v WHERE v.tenant_id = bv.tenant_id AND v.booking_visitor_id = bv.id)
)
SELECT (SELECT count(*) FROM today) AS expected,
       (SELECT count(*) FROM today WHERE identity_review_status IN ('pending', 'rejected')) AS identity_open,
       (SELECT count(*) FROM visitor_bookings b JOIN here ON here.id = b.location_id
        WHERE b.tenant_id = @tenant_id AND b.status = 'pending_approval' AND b.scheduled_end > @now::timestamptz) AS unanswered,
       (SELECT count(*) FROM visit_sessions v JOIN here ON here.id = v.location_id WHERE v.tenant_id = @tenant_id AND v.status = 'inside') AS inside,
       (SELECT count(*) FROM visit_sessions v JOIN here ON here.id = v.location_id
        JOIN visitor_bookings b ON b.tenant_id = v.tenant_id AND b.id = v.booking_id
        JOIN tenant_settings s ON s.tenant_id = v.tenant_id
        WHERE v.tenant_id = @tenant_id AND v.status = 'inside'
          AND b.scheduled_end + make_interval(mins => s.delayed_checkout_minutes) <= @now::timestamptz) AS overdue;

-- name: CompareWeeks :one
-- People and requests of the last 4 weeks, and of the 4 weeks before. Both have the same days of the week.
WITH here AS (
    SELECT l.id, l.created_at FROM locations l
    WHERE l.tenant_id = @tenant_id AND (@everywhere::boolean OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
      AND (sqlc.narg(location_id)::uuid IS NULL OR l.id = sqlc.narg(location_id)::uuid)
), expected AS (
    SELECT count(*) FILTER (WHERE b.scheduled_start > @middle::timestamptz) AS recent, count(*) FILTER (WHERE b.scheduled_start <= @middle::timestamptz) AS before
    FROM visitor_bookings b JOIN here ON here.id = b.location_id
    JOIN booking_visitors bv ON bv.tenant_id = b.tenant_id AND bv.booking_id = b.id
    WHERE b.tenant_id = @tenant_id AND b.status IN ('approved', 'completed', 'no_show')
      AND b.scheduled_start > @since::timestamptz AND b.scheduled_start <= @now::timestamptz
), requests AS (
    SELECT count(*) FILTER (WHERE b.submitted_at > @middle::timestamptz) AS recent, count(*) FILTER (WHERE b.submitted_at <= @middle::timestamptz) AS before
    FROM visitor_bookings b JOIN here ON here.id = b.location_id
    WHERE b.tenant_id = @tenant_id AND b.source <> 'invitation'
      AND b.submitted_at > @since::timestamptz AND b.submitted_at <= @now::timestamptz
      -- Nobody asks for a time that is over, and there is an index on the time of the visit.
      AND b.scheduled_start > @since::timestamptz - interval '1 day'
), entries AS (
    SELECT count(*) FILTER (WHERE v.checked_in_at > @middle::timestamptz) AS recent, count(*) FILTER (WHERE v.checked_in_at <= @middle::timestamptz) AS before
    FROM visit_sessions v JOIN here ON here.id = v.location_id
    WHERE v.tenant_id = @tenant_id AND v.checked_in_at > @since::timestamptz AND v.checked_in_at <= @now::timestamptz
)
SELECT expected.recent AS expected, expected.before AS expected_before, requests.recent AS requests, requests.before AS requests_before,
       entries.recent AS entries, entries.before AS entries_before,
       -- A place that was added in between has no full 4 weeks to compare with.
       coalesce((SELECT min(created_at) <= @since::timestamptz FROM here), false)::boolean AS comparable
FROM expected, requests, entries;

-- name: InsertRestriction :one
INSERT INTO visitor_restrictions (tenant_id, visitor_id, contact_hmac, contact_hint, restriction_type, reason, created_by, starts_at, ends_at, created_at)
VALUES (@tenant_id, @visitor_id, @contact_hmac, @contact_hint, @restriction_type, @reason, @created_by, @now::timestamptz, @ends_at, @now::timestamptz)
RETURNING id;

-- name: LiftRestriction :execrows
UPDATE visitor_restrictions SET lifted_at = @now::timestamptz, lifted_by = @lifted_by::uuid
WHERE tenant_id = @tenant_id AND id = @id AND lifted_at IS NULL;

-- name: ListRestrictions :many
SELECT r.id, r.visitor_id, v.full_name, r.contact_hint, r.restriction_type, r.reason, r.created_at, r.ends_at, r.lifted_at,
       cu.display_name AS created_by, lu.display_name AS lifted_by
FROM visitor_restrictions r
LEFT JOIN visitors v ON v.tenant_id = r.tenant_id AND v.id = r.visitor_id
JOIN users cu ON cu.tenant_id = r.tenant_id AND cu.id = r.created_by
LEFT JOIN users lu ON lu.tenant_id = r.tenant_id AND lu.id = r.lifted_by
WHERE r.tenant_id = @tenant_id
  AND (@include_past::boolean OR r.lifted_at IS NULL AND (r.ends_at IS NULL OR r.ends_at > @now::timestamptz))
  AND (sqlc.narg(visitor_id)::uuid IS NULL OR r.visitor_id = sqlc.narg(visitor_id)::uuid)
  AND (sqlc.narg(before_time)::timestamptz IS NULL OR (r.created_at, r.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY r.created_at DESC, r.id DESC
LIMIT @page_size;

-- name: ListBlockedPasses :many
-- The working passes of people who are not allowed in.
SELECT p.id FROM visitor_passes p JOIN booking_visitors bv ON bv.tenant_id = p.tenant_id AND bv.id = p.booking_visitor_id
WHERE p.tenant_id = @tenant_id AND p.status = 'active' AND app.visitor_restriction(p.tenant_id, bv.visitor_id, @now) = 'blocked'
ORDER BY p.booking_id, p.id;
