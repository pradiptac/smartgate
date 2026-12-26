-- name: InsertAuditLog :exec
INSERT INTO audit_logs (tenant_id, actor_user_id, actor_type, action, resource_type, resource_id,
                        request_id, ip_address, user_agent, before_data, after_data)
VALUES (@tenant_id, @actor_user_id, @actor_type, @action, @resource_type, @resource_id,
        @request_id, @ip_address, @user_agent, @before_data, @after_data);

-- name: ListAuditLogs :many
SELECT a.id, a.actor_user_id, a.actor_type, u.display_name AS actor_name, a.action, a.resource_type, a.resource_id,
       a.request_id, a.ip_address, a.before_data, a.after_data, a.created_at
FROM audit_logs a
LEFT JOIN users u ON u.tenant_id = a.tenant_id AND u.id = a.actor_user_id
WHERE a.tenant_id = @tenant_id
  AND (sqlc.narg(action)::text IS NULL OR a.action = sqlc.narg(action)::text)
  AND (sqlc.narg(resource_type)::text IS NULL OR a.resource_type = sqlc.narg(resource_type)::text)
  AND (sqlc.narg(resource_id)::uuid IS NULL OR a.resource_id = sqlc.narg(resource_id)::uuid)
  AND (sqlc.narg(actor_user_id)::uuid IS NULL OR a.actor_user_id = sqlc.narg(actor_user_id)::uuid)
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR a.created_at >= sqlc.narg(from_time)::timestamptz)
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR a.created_at < sqlc.narg(to_time)::timestamptz)
  AND (sqlc.narg(before_time)::timestamptz IS NULL
       OR (a.created_at, a.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY a.created_at DESC, a.id DESC
LIMIT @page_size;

-- name: InsertOutboxEvent :exec
INSERT INTO outbox_events (id, tenant_id, event_type, payload, secret_ciphertext, expires_at, available_at, max_attempts)
VALUES (@id, @tenant_id, @event_type, @payload, @secret_ciphertext, @expires_at,
        coalesce(sqlc.narg(available_at)::timestamptz, now()), @max_attempts);

-- name: ClaimOutboxEvents :many
-- Crosses tenants, so only the worker role gets rows. Each claim is a lease: if the
-- worker dies, the event becomes due again when the lease ends. An event of a type that the
-- worker does not know waits for one that does.
UPDATE outbox_events AS target SET attempts = target.attempts + 1, available_at = @lease_until::timestamptz
WHERE target.id IN (
    SELECT o.id FROM outbox_events o
    WHERE o.status = 'pending' AND o.available_at <= @now::timestamptz AND o.event_type = ANY (@event_types::text[])
    ORDER BY o.available_at
    LIMIT @batch_size
    FOR UPDATE SKIP LOCKED)
RETURNING target.id, target.tenant_id, target.event_type, target.payload, target.secret_ciphertext,
    target.attempts, target.max_attempts, target.expires_at;

-- name: MeasureOutbox :many
-- Crosses tenants, so only the worker role gets rows. Work that is running or waits for
-- another try is due later, so what is counted here is what nobody took.
SELECT event_type, count(*) AS due, min(available_at)::timestamptz AS oldest FROM outbox_events
WHERE status = 'pending' AND available_at <= @now::timestamptz GROUP BY event_type;

-- name: FinishOutboxEvent :exec
UPDATE outbox_events SET status = @status, finished_at = @now::timestamptz, last_error = @last_error, secret_ciphertext = NULL
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending';

-- name: RetryOutboxEvent :exec
UPDATE outbox_events SET available_at = @available_at, last_error = @last_error
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending';

-- name: InsertNotificationDelivery :exec
INSERT INTO notification_deliveries (tenant_id, outbox_event_id, channel, provider, attempt, status, provider_message_id, error)
VALUES (@tenant_id, @outbox_event_id, @channel, @provider, @attempt, @status, @provider_message_id, @error);

-- name: GetPublicTenantConfig :one
SELECT t.name, t.slug, t.timezone, s.brand_color, s.privacy_notice, s.privacy_notice_version, s.public_booking_enabled
FROM tenants t JOIN tenant_settings s ON s.tenant_id = t.id
WHERE t.id = @tenant_id;
