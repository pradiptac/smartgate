-- Reports count days as the clocks at each location do. Times come back without a zone, as those
-- clocks show them. The first condition on a time only lets the index narrow the search.

-- name: ReportVisits :many
-- Everybody who came in, or with only_inside everybody who is inside now.
SELECT p.full_name, o.name AS organization, e.full_name AS host, d.name AS department, l.name AS location, c.name AS category, b.purpose, b.source,
       vp.pass_number, (v.checked_in_at AT TIME ZONE l.timezone)::timestamp AS came, gi.name AS came_by, (v.checked_out_at AT TIME ZONE l.timezone)::timestamp AS went,
       gx.name AS went_by, (b.scheduled_end AT TIME ZONE l.timezone)::timestamp AS until, v.status, v.closed_reason,
       greatest(0, extract(epoch FROM coalesce(v.checked_out_at, @now::timestamptz) - b.scheduled_end) / 60)::int AS late_minutes,
       count(*) OVER () AS total
FROM visit_sessions v
JOIN visitor_bookings b ON b.tenant_id = v.tenant_id AND b.id = v.booking_id
JOIN booking_visitors bv ON bv.tenant_id = v.tenant_id AND bv.id = v.booking_visitor_id
JOIN visitors p ON p.tenant_id = bv.tenant_id AND p.id = bv.visitor_id
JOIN visitor_passes vp ON vp.tenant_id = v.tenant_id AND vp.id = v.pass_id
JOIN tenant_settings s ON s.tenant_id = v.tenant_id
JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
JOIN locations l ON l.tenant_id = v.tenant_id AND l.id = v.location_id
JOIN gates gi ON gi.tenant_id = v.tenant_id AND gi.id = v.checked_in_gate_id
LEFT JOIN gates gx ON gx.tenant_id = v.tenant_id AND gx.id = v.checked_out_gate_id
LEFT JOIN visitor_organizations o ON o.tenant_id = p.tenant_id AND o.id = p.organization_id
LEFT JOIN visitor_categories c ON c.tenant_id = b.tenant_id AND c.id = b.category_id
LEFT JOIN departments d ON d.tenant_id = e.tenant_id AND d.id = e.department_id
WHERE v.tenant_id = @tenant_id
  AND (@only_inside::boolean AND v.status = 'inside' OR NOT @only_inside::boolean
       AND v.checked_in_at >= @from_day::date - 1 AND v.checked_in_at < @to_day::date + 2
       AND (v.checked_in_at AT TIME ZONE l.timezone)::date BETWEEN @from_day::date AND @to_day::date)
  AND (NOT @only_walk_in::boolean OR b.source = 'walk_in')
  AND (NOT @only_late::boolean OR coalesce(v.checked_out_at, @now::timestamptz) >= b.scheduled_end + make_interval(mins => s.delayed_checkout_minutes))
  AND (sqlc.narg(location_id)::uuid IS NULL OR v.location_id = sqlc.narg(location_id)::uuid)
  AND (sqlc.narg(department_id)::uuid IS NULL OR e.department_id = sqlc.narg(department_id)::uuid)
  AND (sqlc.narg(employee_id)::uuid IS NULL OR b.employee_id = sqlc.narg(employee_id)::uuid)
  AND (sqlc.narg(visitor_id)::uuid IS NULL OR bv.visitor_id = sqlc.narg(visitor_id)::uuid)
  AND (sqlc.narg(gate_id)::uuid IS NULL OR sqlc.narg(gate_id)::uuid IN (v.checked_in_gate_id, v.checked_out_gate_id))
  AND (@everywhere::boolean OR v.location_id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[])
       OR e.department_id = ANY (@in_departments::uuid[]) OR v.checked_in_gate_id = ANY (@in_gates::uuid[]) OR v.checked_out_gate_id = ANY (@in_gates::uuid[]))
ORDER BY v.checked_in_at, v.id
LIMIT @page_size OFFSET @skip;

-- name: ReportMissed :many
-- Everybody on a visit that did not happen, and those who did not come along.
SELECT p.full_name, o.name AS organization, e.full_name AS host, d.name AS department, l.name AS location, b.purpose,
       (b.scheduled_start AT TIME ZONE l.timezone)::timestamp AS planned,
       (CASE WHEN b.status = 'completed' THEN 'no_show' ELSE b.status END)::text AS status, count(*) OVER () AS total
FROM visitor_bookings b
JOIN booking_visitors bv ON bv.tenant_id = b.tenant_id AND bv.booking_id = b.id
JOIN visitors p ON p.tenant_id = bv.tenant_id AND p.id = bv.visitor_id
JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
LEFT JOIN visitor_organizations o ON o.tenant_id = p.tenant_id AND o.id = p.organization_id
LEFT JOIN departments d ON d.tenant_id = e.tenant_id AND d.id = e.department_id
WHERE b.tenant_id = @tenant_id AND b.status IN ('rejected', 'cancelled', 'expired', 'no_show', 'completed')
  AND NOT EXISTS (SELECT 1 FROM visit_sessions v WHERE v.tenant_id = bv.tenant_id AND v.booking_visitor_id = bv.id)
  AND b.scheduled_start >= @from_day::date - 1 AND b.scheduled_start < @to_day::date + 2
  AND (b.scheduled_start AT TIME ZONE l.timezone)::date BETWEEN @from_day::date AND @to_day::date
  AND (sqlc.narg(location_id)::uuid IS NULL OR b.location_id = sqlc.narg(location_id)::uuid)
  AND (sqlc.narg(department_id)::uuid IS NULL OR e.department_id = sqlc.narg(department_id)::uuid)
  AND (sqlc.narg(employee_id)::uuid IS NULL OR b.employee_id = sqlc.narg(employee_id)::uuid)
  AND (sqlc.narg(visitor_id)::uuid IS NULL OR bv.visitor_id = sqlc.narg(visitor_id)::uuid)
  AND (@everywhere::boolean OR b.location_id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]) OR e.department_id = ANY (@in_departments::uuid[]))
ORDER BY b.scheduled_start, bv.id
LIMIT @page_size OFFSET @skip;

-- name: ReportDocuments :many
-- Approved visits that are not over, with somebody whose identity document was not accepted yet.
SELECT p.full_name, o.name AS organization, e.full_name AS host, l.name AS location, (b.scheduled_start AT TIME ZONE l.timezone)::timestamp AS planned,
       bv.identity_review_status AS review, count(*) OVER () AS total
FROM visitor_bookings b
JOIN booking_visitors bv ON bv.tenant_id = b.tenant_id AND bv.booking_id = b.id
JOIN visitors p ON p.tenant_id = bv.tenant_id AND p.id = bv.visitor_id
JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
LEFT JOIN visitor_organizations o ON o.tenant_id = p.tenant_id AND o.id = p.organization_id
WHERE b.tenant_id = @tenant_id AND b.status = 'approved' AND b.scheduled_end > @now::timestamptz AND bv.identity_review_status IN ('pending', 'rejected')
  AND (sqlc.narg(location_id)::uuid IS NULL OR b.location_id = sqlc.narg(location_id)::uuid)
  AND (sqlc.narg(department_id)::uuid IS NULL OR e.department_id = sqlc.narg(department_id)::uuid)
  AND (sqlc.narg(employee_id)::uuid IS NULL OR b.employee_id = sqlc.narg(employee_id)::uuid)
  AND (@everywhere::boolean OR b.location_id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]) OR e.department_id = ANY (@in_departments::uuid[]))
ORDER BY b.scheduled_start, bv.id
LIMIT @page_size OFFSET @skip;

-- name: ReportTotals :many
-- People by the host, department or location of the visit, for visits planned in these days.
WITH people AS (
    SELECT b.status, EXISTS (SELECT 1 FROM visit_sessions v WHERE v.tenant_id = bv.tenant_id AND v.booking_visitor_id = bv.id) AS came,
           (CASE @group_by::text WHEN 'employee' THEN e.id WHEN 'department' THEN d.id ELSE l.id END) AS unit,
           (CASE @group_by::text WHEN 'employee' THEN e.full_name WHEN 'department' THEN d.name ELSE l.name END) AS name,
           (CASE @group_by::text WHEN 'employee' THEN d.name ELSE co.name END) AS part_of
    FROM visitor_bookings b
    JOIN booking_visitors bv ON bv.tenant_id = b.tenant_id AND bv.booking_id = b.id
    JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
    JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
    LEFT JOIN departments d ON d.tenant_id = e.tenant_id AND d.id = e.department_id
    LEFT JOIN companies co ON co.tenant_id = b.tenant_id AND co.id = CASE @group_by::text WHEN 'department' THEN d.company_id ELSE l.company_id END
    WHERE b.tenant_id = @tenant_id AND b.status <> 'draft'
      AND b.scheduled_start >= @from_day::date - 1 AND b.scheduled_start < @to_day::date + 2
      AND (b.scheduled_start AT TIME ZONE l.timezone)::date BETWEEN @from_day::date AND @to_day::date
      AND (sqlc.narg(location_id)::uuid IS NULL OR b.location_id = sqlc.narg(location_id)::uuid)
      AND (sqlc.narg(department_id)::uuid IS NULL OR e.department_id = sqlc.narg(department_id)::uuid)
      AND (@everywhere::boolean OR b.location_id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]) OR e.department_id = ANY (@in_departments::uuid[]))
)
SELECT coalesce(name, 'No department')::text AS name, coalesce(part_of, '')::text AS part_of, count(*) AS planned, count(*) FILTER (WHERE came) AS came,
       count(*) FILTER (WHERE NOT came AND status IN ('no_show', 'completed')) AS missed,
       count(*) FILTER (WHERE status = 'cancelled') AS cancelled,
       count(*) FILTER (WHERE status IN ('rejected', 'expired')) AS declined,
       count(*) FILTER (WHERE NOT came AND status IN ('approved', 'pending_approval')) AS open,
       count(*) OVER () AS total
FROM people GROUP BY unit, name, part_of
ORDER BY count(*) DESC, lower(name), unit
LIMIT @page_size OFFSET @skip;

-- name: ReportGateEvents :many
SELECT ev.event_type, ev.direction, ev.decision_code, ev.reason, (ev.occurred_at AT TIME ZONE l.timezone)::timestamp AS at, g.name AS gate, l.name AS location,
       u.display_name AS operator, rd.name AS device, p.pass_number, vi.full_name, count(*) OVER () AS total
FROM gate_events ev
JOIN gates g ON g.tenant_id = ev.tenant_id AND g.id = ev.gate_id
JOIN locations l ON l.tenant_id = g.tenant_id AND l.id = g.location_id
JOIN users u ON u.tenant_id = ev.tenant_id AND u.id = ev.operator_user_id
LEFT JOIN registered_devices rd ON rd.tenant_id = ev.tenant_id AND rd.id = ev.device_id
LEFT JOIN visitor_passes p ON p.tenant_id = ev.tenant_id AND p.id = ev.pass_id
LEFT JOIN booking_visitors bv ON bv.tenant_id = p.tenant_id AND bv.id = p.booking_visitor_id
LEFT JOIN visitors vi ON vi.tenant_id = bv.tenant_id AND vi.id = bv.visitor_id
WHERE ev.tenant_id = @tenant_id
  AND ev.occurred_at >= @from_day::date - 1 AND ev.occurred_at < @to_day::date + 2
  AND (ev.occurred_at AT TIME ZONE l.timezone)::date BETWEEN @from_day::date AND @to_day::date
  AND (@event_type::text = '' OR ev.event_type = @event_type::text)
  AND (sqlc.narg(location_id)::uuid IS NULL OR l.id = sqlc.narg(location_id)::uuid)
  AND (sqlc.narg(gate_id)::uuid IS NULL OR g.id = sqlc.narg(gate_id)::uuid)
  AND (@everywhere::boolean OR g.id = ANY (@in_gates::uuid[]) OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
ORDER BY ev.occurred_at, ev.id
LIMIT @page_size OFFSET @skip;

-- name: ReportGateTotals :many
SELECT g.name AS gate, l.name AS location, count(*) FILTER (WHERE ev.event_type <> 'denied' AND ev.direction = 'entry') AS entries,
       count(*) FILTER (WHERE ev.event_type <> 'denied' AND ev.direction = 'exit') AS exits,
       count(*) FILTER (WHERE ev.event_type = 'manual_exception') AS exceptions, count(*) FILTER (WHERE ev.event_type = 'denied') AS refusals,
       count(*) OVER () AS total
FROM gate_events ev
JOIN gates g ON g.tenant_id = ev.tenant_id AND g.id = ev.gate_id
JOIN locations l ON l.tenant_id = g.tenant_id AND l.id = g.location_id
WHERE ev.tenant_id = @tenant_id
  AND ev.occurred_at >= @from_day::date - 1 AND ev.occurred_at < @to_day::date + 2
  AND (ev.occurred_at AT TIME ZONE l.timezone)::date BETWEEN @from_day::date AND @to_day::date
  AND (sqlc.narg(location_id)::uuid IS NULL OR l.id = sqlc.narg(location_id)::uuid)
  AND (@everywhere::boolean OR g.id = ANY (@in_gates::uuid[]) OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
GROUP BY g.id, g.name, l.id, l.name
ORDER BY lower(l.name), l.id, lower(g.name), g.id
LIMIT @page_size OFFSET @skip;

-- name: ReportAudit :many
-- The log belongs to no location, so its days are those of UTC.
SELECT (a.created_at AT TIME ZONE 'UTC')::timestamp AS at, a.actor_type, u.display_name AS actor, a.action, a.resource_type, a.resource_id, coalesce(host(a.ip_address), '')::text AS ip_address,
       count(*) OVER () AS total
FROM audit_logs a LEFT JOIN users u ON u.tenant_id = a.tenant_id AND u.id = a.actor_user_id
WHERE a.tenant_id = @tenant_id
  AND a.created_at >= @from_day::date::timestamp AT TIME ZONE 'UTC' AND a.created_at < (@to_day::date + 1)::timestamp AT TIME ZONE 'UTC'
ORDER BY a.created_at, a.id
LIMIT @page_size OFFSET @skip;

-- name: GetUserLabel :one
SELECT u.display_name, t.name AS tenant_name FROM users u JOIN tenants t ON t.id = u.tenant_id WHERE u.tenant_id = @tenant_id AND u.id = @id;
