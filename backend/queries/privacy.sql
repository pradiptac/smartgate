-- name: ListTenantsToClean :many
SELECT app.tenants_to_clean(@since::timestamptz)::uuid;

-- name: StartRetentionJob :one
INSERT INTO data_retention_jobs (tenant_id, data_class, cutoff, status, started_at)
VALUES (@tenant_id, @data_class, @cutoff, 'running', @now::timestamptz) RETURNING id;

-- name: FinishRetentionJob :exec
UPDATE data_retention_jobs SET status = @status, deleted_count = @deleted_count, error = @error, finished_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id;

-- name: WhyVisitorIsNeeded :one
SELECT coalesce(app.visitor_needed_for(@tenant_id, @visitor_id, @now::timestamptz), '')::text;

-- name: LockVisitorsToForget :many
-- Somebody who is inside, expected or on the restriction list stays until that is over. A
-- booking that is being made moves the date, and then this skips the visitor.
SELECT v.id FROM visitors v
WHERE v.tenant_id = @tenant_id AND v.status = 'active' AND v.retention_until <= @now::timestamptz
  AND app.visitor_needed_for(v.tenant_id, v.id, @now::timestamptz) IS NULL
ORDER BY v.retention_until
LIMIT @batch_size
FOR UPDATE OF v SKIP LOCKED;

-- name: ForgetVisitor :exec
-- Past visits stay for the reports, but no longer say who came. Messages about a visit name
-- everybody in it, so they go with the first who is forgotten.
WITH messages AS (
    DELETE FROM notifications n USING booking_visitors bv
    WHERE bv.tenant_id = @tenant_id AND bv.visitor_id = @id AND n.tenant_id = bv.tenant_id
      AND n.resource_id = bv.booking_id
), contacts AS (
    DELETE FROM visitor_contacts c WHERE c.tenant_id = @tenant_id AND c.visitor_id = @id
), vehicles AS (
    DELETE FROM visitor_vehicles c WHERE c.tenant_id = @tenant_id AND c.visitor_id = @id
), consents AS (
    UPDATE consent_records c SET ip_address = NULL WHERE c.tenant_id = @tenant_id AND c.visitor_id = @id
), bookings AS (
    UPDATE visitor_bookings b SET notes = NULL WHERE b.tenant_id = @tenant_id AND b.visitor_id = @id AND b.notes IS NOT NULL
)
UPDATE visitors v SET full_name = 'Deleted visitor', organization_id = NULL, status = 'archived', retention_until = NULL
WHERE v.tenant_id = @tenant_id AND v.id = @id;

-- name: EndDocumentRetention :many
UPDATE visitor_documents SET retention_until = @now::timestamptz
WHERE tenant_id = @tenant_id AND visitor_id = @visitor_id AND deleted_at IS NULL
RETURNING id;

-- name: DeleteOldChallenges :execrows
WITH unused AS (
    UPDATE visitor_documents d SET contact_challenge_id = NULL
    FROM contact_challenges c
    WHERE d.tenant_id = @tenant_id AND c.tenant_id = d.tenant_id AND c.id = d.contact_challenge_id
      AND c.created_at < @before::timestamptz AND (d.visitor_id IS NOT NULL OR d.deleted_at IS NOT NULL)
)
DELETE FROM contact_challenges c
WHERE c.tenant_id = @tenant_id AND c.created_at < @before::timestamptz
  AND NOT EXISTS (SELECT 1 FROM visitor_documents d WHERE d.tenant_id = c.tenant_id AND d.contact_challenge_id = c.id
                  AND d.visitor_id IS NULL AND d.deleted_at IS NULL);

-- name: DeleteOldNotifications :execrows
DELETE FROM notifications WHERE tenant_id = @tenant_id AND created_at < @before::timestamptz;
