-- name: InsertNotification :execrows
-- The ID follows from the outbox event, so that another attempt does not tell somebody twice.
INSERT INTO notifications (id, tenant_id, user_id, event_type, title, body, resource_type, resource_id)
VALUES (@id, @tenant_id, @user_id, @event_type, @title, @body, @resource_type, @resource_id::uuid)
ON CONFLICT (id) DO NOTHING;

-- name: ListNotifications :many
SELECT id, event_type, title, body, resource_type, resource_id, read_at, created_at FROM notifications
WHERE tenant_id = @tenant_id AND user_id = @user_id
  AND (sqlc.narg(before_time)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY created_at DESC, id DESC LIMIT @page_size;

-- name: CountUnread :one
SELECT count(*) FROM notifications WHERE tenant_id = @tenant_id AND user_id = @user_id AND read_at IS NULL;

-- name: MarkNotificationsRead :exec
UPDATE notifications SET read_at = now()
WHERE tenant_id = @tenant_id AND user_id = @user_id AND read_at IS NULL AND created_at <= @until::timestamptz;

-- name: GetNotification :one
SELECT user_id, event_type, title, body, resource_type, resource_id FROM notifications WHERE tenant_id = @tenant_id AND id = @id;

-- name: ReleasePushToken :exec
SELECT app.release_push_token(@token);

-- name: SetPushToken :exec
INSERT INTO push_tokens (tenant_id, user_id, session_id, token, platform)
VALUES (@tenant_id, @user_id, @session_id, @token, @platform)
ON CONFLICT (tenant_id, session_id) DO UPDATE SET token = excluded.token, platform = excluded.platform;

-- name: DeletePushToken :exec
DELETE FROM push_tokens WHERE tenant_id = @tenant_id AND session_id = @session_id;

-- name: ForgetPushTokens :exec
DELETE FROM push_tokens WHERE tenant_id = @tenant_id AND token = ANY (@tokens::text[]);

-- name: ListPushTokens :many
-- Only of apps that are still signed in, by somebody who may still sign in.
SELECT p.token FROM push_tokens p
JOIN user_sessions s ON s.tenant_id = p.tenant_id AND s.id = p.session_id
JOIN users u ON u.tenant_id = p.tenant_id AND u.id = p.user_id
WHERE p.tenant_id = @tenant_id AND p.user_id = @user_id AND s.revoked_at IS NULL AND s.expires_at > @now::timestamptz AND u.status = 'active'
ORDER BY p.created_at, p.id;

-- name: GetPersonOfVisit :one
SELECT v.full_name FROM booking_visitors bv JOIN visitors v ON v.tenant_id = bv.tenant_id AND v.id = bv.visitor_id
WHERE bv.tenant_id = @tenant_id AND bv.id = @id;
