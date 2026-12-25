-- name: ClaimIdempotencyKey :one
-- Writes the key, or returns no row if it was used before. A second request with the same
-- key waits here until the first one has finished.
INSERT INTO idempotency_keys (tenant_id, actor, key, operation, request_hash, resource_id, expires_at)
VALUES (@tenant_id, @actor, @key, @operation, @request_hash, @resource_id::uuid, @expires_at)
ON CONFLICT (tenant_id, actor, operation, key) DO NOTHING
RETURNING resource_id;

-- name: GetIdempotencyKey :one
SELECT request_hash, resource_id::uuid AS resource_id FROM idempotency_keys
WHERE tenant_id = @tenant_id AND actor = @actor AND operation = @operation AND key = @key;

-- name: DeleteOldIdempotencyKeys :exec
DELETE FROM idempotency_keys WHERE tenant_id = @tenant_id AND expires_at <= @now::timestamptz;

-- name: GetBookingPolicy :one
SELECT public_booking_enabled, approval_expiry_minutes, privacy_notice, privacy_notice_version
FROM tenant_settings WHERE tenant_id = @tenant_id;

-- name: LockBookingPolicy :one
SELECT public_booking_enabled, approval_expiry_minutes, privacy_notice, privacy_notice_version
FROM tenant_settings WHERE tenant_id = @tenant_id FOR UPDATE;

-- name: UpdateBookingPolicy :exec
UPDATE tenant_settings SET public_booking_enabled = @public_booking_enabled, approval_expiry_minutes = @approval_expiry_minutes,
    privacy_notice = @privacy_notice, privacy_notice_version = @privacy_notice_version
WHERE tenant_id = @tenant_id;

-- name: ListActiveCategories :many
SELECT id, name, requires_document FROM visitor_categories
WHERE tenant_id = @tenant_id AND is_active ORDER BY lower(name), id;

-- name: GetActiveLocation :one
-- The lock keeps the location from being deactivated before the visit is written.
SELECT id, company_id, name, timezone, address FROM locations
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active' FOR SHARE;

-- name: GetHost :one
-- An employee to visit. Visitors can only choose those who take visitors at the location.
SELECT e.id, e.full_name FROM employees e
WHERE e.tenant_id = @tenant_id AND e.id = @id AND e.status = 'active'
  AND (NOT @public::boolean OR e.accepts_visitors AND EXISTS (
        SELECT 1 FROM employee_location_assignments a
        WHERE a.tenant_id = e.tenant_id AND a.employee_id = e.id AND a.location_id = @location_id));

-- name: FindReturningVisitor :one
-- Somebody known by the same contact and the same name. A name alone never matches.
SELECT v.id FROM visitors v JOIN visitor_contacts c ON c.tenant_id = v.tenant_id AND c.visitor_id = v.id
WHERE v.tenant_id = @tenant_id AND v.status = 'active' AND lower(v.full_name) = lower(@full_name::text)
  AND c.contact_type = @contact_type AND c.lookup_hmac = @lookup_hmac
ORDER BY v.created_at, v.id LIMIT 1
FOR UPDATE OF v;

-- name: ExtendVisitorRetention :exec
UPDATE visitors v SET retention_until = greatest(v.retention_until, @visit_end::timestamptz + make_interval(days => s.visitor_retention_days))
FROM tenant_settings s, booking_visitors bv
WHERE s.tenant_id = v.tenant_id AND bv.tenant_id = v.tenant_id AND bv.visitor_id = v.id
  AND v.tenant_id = @tenant_id AND bv.booking_id = @booking_id;

-- name: InsertBooking :exec
INSERT INTO visitor_bookings (id, tenant_id, visitor_id, employee_id, location_id, category_id, source, purpose,
                              scheduled_start, scheduled_end, status, public_token_hash, created_by, submitted_at, created_at)
VALUES (@id, @tenant_id, @visitor_id, @employee_id, @location_id, @category_id, @source, @purpose,
        @scheduled_start, @scheduled_end, 'pending_approval', @public_token_hash::bytea, @created_by, @now::timestamptz, @now::timestamptz);

-- name: InsertBookingVisitor :exec
INSERT INTO booking_visitors (id, tenant_id, booking_id, visitor_id, is_primary, identity_review_status, created_at)
VALUES (@id, @tenant_id, @booking_id, @visitor_id, @is_primary, @identity_review_status, @now::timestamptz);

-- name: InsertConsent :exec
INSERT INTO consent_records (tenant_id, visitor_id, booking_id, purpose, notice_version, given_at, ip_address)
VALUES (@tenant_id, @visitor_id, @booking_id, 'visit', @notice_version, @now::timestamptz, @ip_address);

-- name: HasConsent :one
SELECT EXISTS (SELECT 1 FROM consent_records
               WHERE tenant_id = @tenant_id AND booking_id = @booking_id::uuid AND notice_version >= @notice_version);

-- name: ClaimUploads :many
-- Takes the files that a verified contact sent into the visitor's record.
UPDATE visitor_documents SET visitor_id = @visitor_id::uuid
WHERE tenant_id = @tenant_id AND id = ANY (@ids::uuid[]) AND contact_challenge_id = @contact_challenge_id::uuid
  AND visitor_id IS NULL AND deleted_at IS NULL AND scan_status IN ('quarantined', 'clean')
RETURNING id;

-- name: AttachDocuments :exec
INSERT INTO booking_attachments (tenant_id, booking_visitor_id, document_id, created_at)
SELECT @tenant_id::uuid, @booking_visitor_id::uuid, unnest(@ids::uuid[]), @now::timestamptz;

-- name: AttachKnownDocuments :exec
-- What reception already has of a visitor. It must still be reviewed for the new visit.
INSERT INTO booking_attachments (tenant_id, booking_visitor_id, document_id, created_at)
SELECT d.tenant_id, @booking_visitor_id::uuid, d.id, @now::timestamptz FROM visitor_documents d
WHERE d.tenant_id = @tenant_id AND d.visitor_id = @visitor_id::uuid AND d.deleted_at IS NULL
  AND d.scan_status IN ('quarantined', 'clean') AND d.review_status <> 'rejected'
  AND NOT EXISTS (SELECT 1 FROM visitor_documents n
                  WHERE n.tenant_id = d.tenant_id AND n.document_group_id = d.document_group_id
                    AND n.version > d.version AND n.scan_status = 'clean')
ON CONFLICT DO NOTHING;

-- name: AttachToOpenBookings :many
-- A document that arrives later counts for every visit that is still ahead.
INSERT INTO booking_attachments (tenant_id, booking_visitor_id, document_id, created_at)
SELECT bv.tenant_id, bv.id, @document_id::uuid, @now::timestamptz
FROM booking_visitors bv JOIN visitor_bookings b ON b.tenant_id = bv.tenant_id AND b.id = bv.booking_id
WHERE bv.tenant_id = @tenant_id AND bv.visitor_id = @visitor_id AND b.status IN ('pending_approval', 'approved')
ON CONFLICT DO NOTHING
RETURNING booking_visitor_id;

-- name: ReopenIdentityReview :exec
UPDATE booking_visitors SET identity_review_status = 'pending', identity_reviewed_at = NULL, identity_reviewed_by = NULL
WHERE tenant_id = @tenant_id AND id = ANY (@ids::uuid[]) AND identity_review_status = 'rejected';

-- name: KeepDocumentsUntilVisit :exec
-- A file stays at least until the day after the last visit that needs it.
UPDATE visitor_documents d SET retention_until = greatest(d.retention_until, visits.last_end + interval '1 day')
FROM (SELECT a.document_id, max(b.scheduled_end) AS last_end
      FROM booking_attachments a
      JOIN booking_visitors bv ON bv.tenant_id = a.tenant_id AND bv.id = a.booking_visitor_id
      JOIN visitor_bookings b ON b.tenant_id = bv.tenant_id AND b.id = bv.booking_id
      WHERE a.tenant_id = @tenant_id AND b.status IN ('pending_approval', 'approved')
        AND (b.id = sqlc.narg(booking_id)::uuid OR a.document_id = sqlc.narg(document_id)::uuid)
      GROUP BY a.document_id) visits
WHERE d.tenant_id = @tenant_id AND d.id = visits.document_id AND d.deleted_at IS NULL;

-- name: RecordIdentityReview :many
-- A decision about a document counts for the visits still ahead for which it was given.
-- Rejecting one document does not undo another that was accepted for the same visit.
UPDATE booking_visitors bv SET identity_review_status = @decision::text, identity_reviewed_at = @now::timestamptz, identity_reviewed_by = @reviewer::uuid
FROM visitor_bookings b, booking_attachments a
WHERE bv.tenant_id = @tenant_id AND b.tenant_id = bv.tenant_id AND b.id = bv.booking_id
  AND a.tenant_id = bv.tenant_id AND a.booking_visitor_id = bv.id AND a.document_id = @document_id
  AND b.status IN ('pending_approval', 'approved')
  AND bv.identity_review_status NOT IN ('not_required', @decision::text)
  AND (@decision::text = 'verified' OR NOT EXISTS (
        SELECT 1 FROM booking_attachments other
        JOIN visitor_documents d ON d.tenant_id = other.tenant_id AND d.id = other.document_id AND d.review_status = 'verified'
        JOIN visitor_document_reviews r ON r.tenant_id = d.tenant_id AND r.document_id = d.id
                                       AND r.decision = 'verified' AND r.created_at >= other.created_at
        WHERE other.tenant_id = a.tenant_id AND other.booking_visitor_id = a.booking_visitor_id AND other.document_id <> a.document_id))
RETURNING bv.booking_id, bv.is_primary;

-- name: InsertApproval :exec
INSERT INTO booking_approvals (id, tenant_id, booking_id, approver_employee_id, expires_at, created_at)
VALUES (@id, @tenant_id, @booking_id, @approver_employee_id, @expires_at, @now::timestamptz);

-- name: InsertDecidedApproval :exec
-- The meeting person changes an approved visit: a decision without a request.
INSERT INTO booking_approvals (tenant_id, booking_id, approver_employee_id, expires_at, decision, decided_by, comment, decided_at, created_at)
VALUES (@tenant_id, @booking_id, @approver_employee_id, @now::timestamptz, 'approved', @decided_by::uuid, @comment, @now::timestamptz, @now::timestamptz);

-- name: DecideApproval :execrows
UPDATE booking_approvals SET decision = @decision, decided_by = @decided_by::uuid, decided_at = @now::timestamptz, comment = @comment, is_override = @is_override
WHERE tenant_id = @tenant_id AND id = @id AND decision = 'pending';

-- name: SupersedeApproval :exec
UPDATE booking_approvals SET decision = 'superseded' WHERE tenant_id = @tenant_id AND booking_id = @booking_id AND decision = 'pending';

-- name: LockBooking :one
-- Changes to one booking happen one after another.
SELECT b.id, b.tenant_id, b.visitor_id, b.employee_id, b.location_id, l.company_id, b.source, b.scheduled_start, b.scheduled_end,
       b.status, b.public_token_hash
FROM visitor_bookings b JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
WHERE b.tenant_id = @tenant_id AND b.id = @id
FOR UPDATE OF b;

-- name: GetOpenApproval :one
SELECT id, expires_at FROM booking_approvals WHERE tenant_id = @tenant_id AND booking_id = @booking_id AND decision = 'pending';

-- name: GetApproval :one
SELECT id, booking_id, decision, decided_by, expires_at FROM booking_approvals WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetBookingStatus :exec
UPDATE visitor_bookings SET status = @status, decided_at = coalesce(sqlc.narg(decided_at)::timestamptz, decided_at)
WHERE tenant_id = @tenant_id AND id = @id;

-- name: MoveBooking :exec
UPDATE visitor_bookings SET scheduled_start = @scheduled_start, scheduled_end = @scheduled_end WHERE tenant_id = @tenant_id AND id = @id;

-- name: InsertBookingHistory :exec
INSERT INTO booking_status_history (tenant_id, booking_id, from_status, to_status, changed_by, reason, created_at)
VALUES (@tenant_id, @booking_id, @from_status, @to_status, @changed_by, @reason, @now::timestamptz);

-- name: ListBookingHistory :many
SELECT h.from_status, h.to_status, h.reason, h.created_at, u.display_name AS changed_by_name
FROM booking_status_history h LEFT JOIN users u ON u.tenant_id = h.tenant_id AND u.id = h.changed_by
WHERE h.tenant_id = @tenant_id AND h.booking_id = @booking_id
ORDER BY h.position;

-- name: InsertReschedule :exec
INSERT INTO booking_reschedule_requests (tenant_id, booking_id, requested_by, requested_by_user_id, previous_start, previous_end,
                                         proposed_start, proposed_end, reason, status, decided_by, decided_at, created_at)
VALUES (@tenant_id, @booking_id, @requested_by, @requested_by_user_id, @previous_start, @previous_end,
        @proposed_start, @proposed_end, @reason, @status, @decided_by, @decided_at, @now::timestamptz);

-- name: CloseReschedule :exec
UPDATE booking_reschedule_requests SET status = @status, decided_by = @decided_by, decided_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND booking_id = @booking_id AND status = 'pending';

-- name: ListUnanswerable :many
-- The open requests of a meeting person who cannot answer them.
SELECT a.booking_id, a.id AS approval_id, a.expires_at FROM booking_approvals a
JOIN visitor_bookings b ON b.tenant_id = a.tenant_id AND b.id = a.booking_id
WHERE a.tenant_id = @tenant_id AND a.approver_employee_id = @employee_id AND a.decision = 'pending' AND b.status = 'pending_approval'
  AND NOT app.can_answer_requests(a.tenant_id, a.approver_employee_id);

-- name: HasVisitSession :one
SELECT EXISTS (SELECT 1 FROM visit_sessions WHERE tenant_id = @tenant_id AND booking_id = @booking_id);

-- name: ListBookings :many
-- Without everywhere, only bookings at the given places or, with employee_id, of one host.
SELECT b.id, b.status, b.source, b.purpose, b.scheduled_start, b.scheduled_end, b.submitted_at, b.created_at,
       b.location_id, l.name AS location_name, l.timezone, l.company_id, b.employee_id, e.full_name AS host_name,
       d.name AS host_department, (b.status = 'pending_approval' AND NOT app.can_answer_requests(b.tenant_id, b.employee_id))::boolean AS needs_fallback,
       c.name AS category_name, v.full_name AS visitor_name, o.name AS organization,
       a.id AS approval_id, a.expires_at AS approval_expires_at,
       r.previous_start AS moved_from_start, r.previous_end AS moved_from_end, r.reason AS moved_reason, r.requested_by AS moved_by,
       coalesce(last.decision, '')::text AS last_decision, last.comment AS last_comment, coalesce(last.is_override, false)::boolean AS last_override, last.decided_at AS last_decided_at,
       du.display_name AS last_decided_by
FROM visitor_bookings b
JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
LEFT JOIN departments d ON d.tenant_id = e.tenant_id AND d.id = e.department_id
JOIN visitors v ON v.tenant_id = b.tenant_id AND v.id = b.visitor_id
LEFT JOIN visitor_organizations o ON o.tenant_id = v.tenant_id AND o.id = v.organization_id
LEFT JOIN visitor_categories c ON c.tenant_id = b.tenant_id AND c.id = b.category_id
LEFT JOIN booking_approvals a ON a.tenant_id = b.tenant_id AND a.booking_id = b.id AND a.decision = 'pending'
LEFT JOIN booking_reschedule_requests r ON r.tenant_id = b.tenant_id AND r.booking_id = b.id AND r.status = 'pending'
LEFT JOIN LATERAL (
    SELECT x.decision, x.comment, x.is_override, x.decided_at, x.decided_by FROM booking_approvals x
    WHERE x.tenant_id = b.tenant_id AND x.booking_id = b.id AND x.decision IN ('approved', 'rejected')
    ORDER BY x.decided_at DESC, x.created_at DESC LIMIT 1) last ON true
LEFT JOIN users du ON du.tenant_id = b.tenant_id AND du.id = last.decided_by
WHERE b.tenant_id = @tenant_id
  AND (sqlc.narg(id)::uuid IS NULL OR b.id = sqlc.narg(id)::uuid)
  AND (sqlc.narg(employee_id)::uuid IS NULL OR b.employee_id = sqlc.narg(employee_id)::uuid)
  AND (sqlc.narg(visitor_id)::uuid IS NULL OR EXISTS (
        SELECT 1 FROM booking_visitors bv WHERE bv.tenant_id = b.tenant_id AND bv.booking_id = b.id AND bv.visitor_id = sqlc.narg(visitor_id)::uuid))
  AND (sqlc.narg(location_id)::uuid IS NULL OR b.location_id = sqlc.narg(location_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR b.status = sqlc.narg(status)::text)
  AND (sqlc.narg(ends_after)::timestamptz IS NULL OR b.scheduled_end > sqlc.narg(ends_after)::timestamptz)
  AND (sqlc.narg(starts_before)::timestamptz IS NULL OR b.scheduled_start < sqlc.narg(starts_before)::timestamptz)
  AND (NOT @only_fallback::boolean OR b.status = 'pending_approval' AND NOT app.can_answer_requests(b.tenant_id, b.employee_id))
  AND (@search::text = '' OR strpos(lower(e.full_name), lower(@search::text)) > 0 OR strpos(lower(o.name), lower(@search::text)) > 0 OR EXISTS (
        SELECT 1 FROM booking_visitors bv JOIN visitors p ON p.tenant_id = bv.tenant_id AND p.id = bv.visitor_id
        WHERE bv.tenant_id = b.tenant_id AND bv.booking_id = b.id AND strpos(lower(p.full_name), lower(@search::text)) > 0)
       OR EXISTS (SELECT 1 FROM visitor_passes vp WHERE vp.tenant_id = b.tenant_id AND vp.booking_id = b.id AND vp.pass_number = upper(@search::text)))
  AND (sqlc.narg(contact_hmac)::bytea IS NULL OR EXISTS (
        SELECT 1 FROM booking_visitors bv JOIN visitor_contacts vc ON vc.tenant_id = bv.tenant_id AND vc.visitor_id = bv.visitor_id
        WHERE bv.tenant_id = b.tenant_id AND bv.booking_id = b.id AND vc.lookup_hmac = sqlc.narg(contact_hmac)::bytea))
  AND (@everywhere::boolean OR b.location_id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
  AND (sqlc.narg(after_time)::timestamptz IS NULL
       OR NOT @newest_first::boolean AND (b.scheduled_start, b.id) > (sqlc.narg(after_time)::timestamptz, sqlc.narg(after_id)::uuid)
       OR @newest_first::boolean AND (b.scheduled_start, b.id) < (sqlc.narg(after_time)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY CASE WHEN @newest_first::boolean THEN b.scheduled_start END DESC, CASE WHEN @newest_first::boolean THEN b.id END DESC,
         b.scheduled_start, b.id
LIMIT @page_size;

-- name: ListBookingPeople :many
SELECT bv.id, bv.booking_id, bv.visitor_id, bv.is_primary, bv.identity_review_status, v.full_name, s.checked_in_at, s.checked_out_at
FROM booking_visitors bv JOIN visitors v ON v.tenant_id = bv.tenant_id AND v.id = bv.visitor_id
LEFT JOIN visit_sessions s ON s.tenant_id = bv.tenant_id AND s.booking_visitor_id = bv.id
WHERE bv.tenant_id = @tenant_id AND bv.booking_id = ANY (@booking_ids::uuid[])
ORDER BY bv.is_primary DESC, lower(v.full_name), bv.id;

-- name: GetPublicBooking :one
-- What somebody with the link may see: nobody's contact details. Names come with the passes.
SELECT b.id, b.visitor_id, b.status, b.purpose, b.scheduled_start, b.scheduled_end, b.source, l.name AS location_name, l.address, l.timezone,
       e.full_name AS host_name, e.designation AS host_designation, t.name AS tenant_name, t.slug AS tenant_slug, t.status AS tenant_status,
       s.brand_color, s.privacy_notice, s.privacy_notice_version, a.expires_at AS approval_expires_at, last.comment AS decision_comment,
       (SELECT h.reason FROM booking_status_history h WHERE h.tenant_id = b.tenant_id AND h.booking_id = b.id
        ORDER BY h.position DESC LIMIT 1) AS last_reason,
       bv.id AS person_id, bv.identity_review_status,
       (SELECT count(*) FROM booking_visitors p WHERE p.tenant_id = b.tenant_id AND p.booking_id = b.id) AS people
FROM visitor_bookings b
JOIN tenants t ON t.id = b.tenant_id
JOIN tenant_settings s ON s.tenant_id = b.tenant_id
JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
JOIN booking_visitors bv ON bv.tenant_id = b.tenant_id AND bv.booking_id = b.id AND bv.is_primary
LEFT JOIN booking_approvals a ON a.tenant_id = b.tenant_id AND a.booking_id = b.id AND a.decision = 'pending'
LEFT JOIN LATERAL (
    SELECT x.comment FROM booking_approvals x
    WHERE x.tenant_id = b.tenant_id AND x.booking_id = b.id AND x.decision IN ('approved', 'rejected')
    ORDER BY x.decided_at DESC, x.created_at DESC LIMIT 1) last ON true
WHERE b.tenant_id = @tenant_id AND b.public_token_hash = @public_token_hash::bytea;

-- name: ListPersonDocuments :many
-- The state of what one person gave for a visit, the newest first.
SELECT d.id, d.document_type, d.scan_status, d.review_status, d.deleted_at,
       (SELECT r.reason FROM visitor_document_reviews r WHERE r.tenant_id = d.tenant_id AND r.document_id = d.id
        ORDER BY r.created_at DESC, r.id LIMIT 1) AS reason
FROM booking_attachments a JOIN visitor_documents d ON d.tenant_id = a.tenant_id AND d.id = a.document_id
WHERE a.tenant_id = @tenant_id AND a.booking_visitor_id = @booking_visitor_id
ORDER BY d.created_at DESC, d.id;

-- name: CountVisitorUploads :one
SELECT count(*) FROM visitor_documents
WHERE tenant_id = @tenant_id AND visitor_id = @visitor_id::uuid AND uploaded_by IS NULL AND created_at > @since::timestamptz;

-- name: GetMessageBooking :one
-- Everything that a message about a visit can mention.
SELECT b.id, b.visitor_id, b.employee_id, b.location_id, b.status, b.purpose, b.scheduled_start, b.scheduled_end, b.source,
       t.name AS tenant_name, t.slug AS tenant_slug, l.name AS location_name, l.timezone, v.full_name AS visitor_name, o.name AS organization,
       e.full_name AS host_name, e.status AS host_status, e.work_email, e.work_mobile,
       app.can_answer_requests(b.tenant_id, b.employee_id)::boolean AS host_answers, a.id AS approval_id, a.expires_at AS approval_expires_at,
       hu.id AS host_user_id,
       (SELECT count(*) FROM booking_visitors p WHERE p.tenant_id = b.tenant_id AND p.booking_id = b.id) AS people,
       (SELECT x.comment FROM booking_approvals x WHERE x.tenant_id = b.tenant_id AND x.booking_id = b.id AND x.decision IN ('approved', 'rejected')
        ORDER BY x.decided_at DESC, x.created_at DESC LIMIT 1) AS decision_comment,
       (SELECT h.reason FROM booking_status_history h WHERE h.tenant_id = b.tenant_id AND h.booking_id = b.id
        ORDER BY h.position DESC LIMIT 1) AS last_reason
FROM visitor_bookings b
JOIN tenants t ON t.id = b.tenant_id
JOIN locations l ON l.tenant_id = b.tenant_id AND l.id = b.location_id
JOIN visitors v ON v.tenant_id = b.tenant_id AND v.id = b.visitor_id
LEFT JOIN visitor_organizations o ON o.tenant_id = v.tenant_id AND o.id = v.organization_id
JOIN employees e ON e.tenant_id = b.tenant_id AND e.id = b.employee_id
LEFT JOIN users hu ON hu.tenant_id = b.tenant_id AND hu.employee_id = b.employee_id AND hu.status = 'active'
LEFT JOIN booking_approvals a ON a.tenant_id = b.tenant_id AND a.booking_id = b.id AND a.decision = 'pending'
WHERE b.tenant_id = @tenant_id AND b.id = @id;

-- name: ListFallbackApprovers :many
-- Who can answer when the meeting person cannot. The configured role comes first.
SELECT DISTINCT u.id, (r.key = s.approval_fallback_role_key) AS preferred
FROM users u
JOIN tenant_settings s ON s.tenant_id = u.tenant_id
JOIN user_roles ur ON ur.tenant_id = u.tenant_id AND ur.user_id = u.id
JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
JOIN role_permissions rp ON rp.tenant_id = r.tenant_id AND rp.role_id = r.id AND rp.permission_key = 'booking.approve.override'
JOIN locations l ON l.tenant_id = u.tenant_id AND l.id = @location_id
LEFT JOIN employees e ON e.tenant_id = u.tenant_id AND e.id = u.employee_id
WHERE u.tenant_id = @tenant_id AND u.status = 'active' AND coalesce(e.status = 'active', true)
  AND (ur.scope_mode = 'tenant' OR EXISTS (
        SELECT 1 FROM role_scopes rs WHERE rs.tenant_id = ur.tenant_id AND rs.user_role_id = ur.id
          AND (rs.location_id = l.id OR rs.company_id = l.company_id)))
ORDER BY preferred DESC, u.id;
