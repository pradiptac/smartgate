-- name: ListMessageTemplates :many
SELECT event_type, channel, subject, body FROM notification_templates
WHERE tenant_id = @tenant_id AND locale = 'en' AND is_active;

-- name: FindMessageTemplate :one
SELECT subject, body FROM notification_templates
WHERE tenant_id = @tenant_id AND event_type = @event_type AND channel = @channel AND locale = 'en' AND is_active;

-- name: SetMessageTemplate :exec
INSERT INTO notification_templates (tenant_id, event_type, channel, subject, body)
VALUES (@tenant_id, @event_type, @channel, @subject, @body)
ON CONFLICT (tenant_id, event_type, channel, locale) DO UPDATE SET subject = excluded.subject, body = excluded.body, is_active = true;

-- name: DropMessageTemplate :execrows
UPDATE notification_templates SET is_active = false
WHERE tenant_id = @tenant_id AND event_type = @event_type AND channel = @channel AND locale = 'en' AND is_active;

-- name: WasDelivered :one
-- Whether an earlier attempt sent this message, and its worker died before it could say so.
SELECT EXISTS (SELECT 1 FROM notification_deliveries
               WHERE tenant_id = @tenant_id AND outbox_event_id = @outbox_event_id AND channel = @channel AND status = 'sent');

-- name: ListMessages :many
-- No address, no content and no secret: what kind of message it was and what became of it.
WITH messages AS (
    SELECT o.id, o.event_type, coalesce(o.payload ->> 'about', o.payload ->> 'purpose', '')::text AS about,
           o.attempts, o.last_error, o.available_at, o.expires_at, o.finished_at, o.created_at,
           coalesce((SELECT array_agg(DISTINCT d.channel ORDER BY d.channel) FROM notification_deliveries d
                     WHERE d.tenant_id = o.tenant_id AND d.outbox_event_id = o.id), '{}')::text[] AS channels,
           (CASE WHEN o.status = 'pending' AND o.attempts = 0 THEN 'planned'
                 WHEN o.status = 'pending' THEN 'retrying'
                 WHEN o.last_error = 'expired' THEN 'dropped'
                 WHEN o.status = 'dead' THEN 'failed'
                 WHEN EXISTS (SELECT 1 FROM notification_deliveries d
                              WHERE d.tenant_id = o.tenant_id AND d.outbox_event_id = o.id AND d.status = 'sent') THEN 'sent'
                 ELSE 'dropped' END)::text AS state
    FROM outbox_events o
    WHERE o.tenant_id = @tenant_id AND o.event_type = ANY (@event_types::text[])
)
SELECT m.id, m.event_type, m.about, m.attempts, m.last_error, m.available_at, m.expires_at, m.finished_at, m.created_at, m.channels, m.state FROM messages m
WHERE (@state::text = '' OR m.state = @state::text)
  AND (sqlc.narg(before_time)::timestamptz IS NULL OR (m.created_at, m.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY m.created_at DESC, m.id DESC
LIMIT @page_size;

-- name: LockMessage :one
SELECT event_type, status, attempts, last_error, expires_at FROM outbox_events
WHERE tenant_id = @tenant_id AND id = @id AND event_type = ANY (@event_types::text[]) FOR UPDATE;

-- name: ReviveMessage :exec
-- The count of attempts goes on, so that the log of deliveries stays in order.
UPDATE outbox_events SET status = 'pending', finished_at = NULL, available_at = @now::timestamptz, max_attempts = attempts + @more::integer
WHERE tenant_id = @tenant_id AND id = @id AND status = 'dead';

-- name: GetDepartureRule :one
SELECT delayed_checkout_minutes FROM tenant_settings WHERE tenant_id = @tenant_id;

-- name: GetLateVisit :one
SELECT v.status, v.booking_id, v.booking_visitor_id, v.location_id, (b.scheduled_end + make_interval(mins => s.delayed_checkout_minutes))::timestamptz AS late_from
FROM visit_sessions v
JOIN visitor_bookings b ON b.tenant_id = v.tenant_id AND b.id = v.booking_id
JOIN tenant_settings s ON s.tenant_id = v.tenant_id
WHERE v.tenant_id = @tenant_id AND v.id = @id;

-- name: ListUsersWho :many
SELECT u.id FROM users u
WHERE u.tenant_id = @tenant_id AND u.id IN (SELECT app.users_who(@tenant_id, @permission::text, @location_id::uuid))
ORDER BY u.id;

-- name: SendAlert :one
-- One message for each person and each way to reach them, so that a mail server that is down
-- holds up nothing else and nobody gets a second copy. The audience is everybody who works at the
-- location or may open its register, everybody with a visitor there, and the visitors inside.
WITH reached AS (
    SELECT app.users_who(@tenant_id::uuid, 'emergency.read', @location_id::uuid) AS id
), staff AS (
    SELECT e.id AS employee_id, u.id AS user_id, e.work_email, e.work_mobile
    FROM employees e
    LEFT JOIN users u ON u.tenant_id = e.tenant_id AND u.employee_id = e.id AND u.status = 'active'
    WHERE e.tenant_id = @tenant_id::uuid AND e.status = 'active'
      AND (EXISTS (SELECT 1 FROM employee_location_assignments a WHERE a.tenant_id = e.tenant_id AND a.employee_id = e.id AND a.location_id = @location_id::uuid)
           OR EXISTS (SELECT 1 FROM visit_sessions v JOIN visitor_bookings b ON b.tenant_id = v.tenant_id AND b.id = v.booking_id
                      WHERE v.tenant_id = e.tenant_id AND v.status = 'inside' AND v.location_id = @location_id::uuid AND b.employee_id = e.id)
           OR u.id IN (SELECT id FROM reached))
    UNION ALL
    SELECT NULL, u.id, NULL, NULL FROM users u
    WHERE u.tenant_id = @tenant_id::uuid AND u.employee_id IS NULL AND u.id IN (SELECT id FROM reached)
), inside AS (
    SELECT DISTINCT bv.visitor_id FROM visit_sessions v
    JOIN booking_visitors bv ON bv.tenant_id = v.tenant_id AND bv.id = v.booking_visitor_id
    WHERE v.tenant_id = @tenant_id::uuid AND v.status = 'inside' AND v.location_id = @location_id::uuid
), messages AS (
    SELECT jsonb_build_object('user_id', user_id, 'by', 'app') AS who FROM staff WHERE user_id IS NOT NULL
    UNION ALL SELECT jsonb_build_object('user_id', user_id, 'by', 'account') FROM staff WHERE employee_id IS NULL
    UNION ALL SELECT jsonb_build_object('employee_id', employee_id, 'by', 'email') FROM staff WHERE work_email IS NOT NULL
    UNION ALL SELECT jsonb_build_object('employee_id', employee_id, 'by', 'sms') FROM staff WHERE work_mobile IS NOT NULL
    UNION ALL SELECT jsonb_build_object('visitor_id', visitor_id, 'by', 'contact') FROM inside
), queued AS (
    INSERT INTO outbox_events (tenant_id, event_type, payload, expires_at)
    SELECT @tenant_id::uuid, @event_type::text, who || jsonb_build_object('alert_id', @id::uuid, 'about', @kind::text), @expires_at::timestamptz FROM messages
)
INSERT INTO emergency_alerts (id, tenant_id, location_id, kind, message, sent_by, idempotency_key, staff, visitors, created_at)
SELECT @id::uuid, @tenant_id::uuid, @location_id::uuid, @kind::text, @message, @sent_by, @idempotency_key,
       (SELECT count(*) FROM staff), (SELECT count(*) FROM inside), @now::timestamptz
RETURNING staff, visitors;

-- name: ListAlerts :many
SELECT a.id, a.kind, a.message, a.staff, a.visitors, a.created_at, a.idempotency_key, a.location_id, l.name AS location_name, l.timezone, u.display_name AS sent_by
FROM emergency_alerts a
JOIN locations l ON l.tenant_id = a.tenant_id AND l.id = a.location_id
JOIN users u ON u.tenant_id = a.tenant_id AND u.id = a.sent_by
WHERE a.tenant_id = @tenant_id
  AND (@everywhere::boolean OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
ORDER BY a.created_at DESC, a.id DESC LIMIT 20;

-- name: FindAlertByKey :one
SELECT id, kind, message, location_id, staff, visitors, created_at FROM emergency_alerts
WHERE tenant_id = @tenant_id AND sent_by = @sent_by AND idempotency_key = @idempotency_key;

-- name: GetAlert :one
SELECT a.kind, a.message, a.created_at, l.name AS location_name, l.timezone, t.name AS tenant_name
FROM emergency_alerts a
JOIN locations l ON l.tenant_id = a.tenant_id AND l.id = a.location_id
JOIN tenants t ON t.id = a.tenant_id
WHERE a.tenant_id = @tenant_id AND a.id = @id;

-- name: GetWorkContact :one
SELECT work_email, work_mobile FROM employees WHERE tenant_id = @tenant_id AND id = @id AND status = 'active';
