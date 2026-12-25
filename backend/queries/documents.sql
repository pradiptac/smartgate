-- name: LockDocument :one
SELECT * FROM visitor_documents WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: GetDocument :one
SELECT * FROM visitor_documents WHERE tenant_id = @tenant_id AND id = @id;

-- name: NextDocumentVersion :one
SELECT (max(version) + 1)::integer FROM visitor_documents
WHERE tenant_id = @tenant_id AND document_group_id = @document_group_id;

-- name: CountContactDocuments :one
SELECT count(*) FROM visitor_documents WHERE tenant_id = @tenant_id AND contact_challenge_id = @contact_challenge_id;

-- name: InsertDocument :exec
INSERT INTO visitor_documents (id, tenant_id, visitor_id, contact_challenge_id, uploaded_by, document_group_id, version,
                               document_type, object_key, mime_type, file_size_bytes, created_at)
VALUES (@id, @tenant_id, @visitor_id, @contact_challenge_id, @uploaded_by, @document_group_id, @version,
        @document_type, @object_key, @mime_type, @file_size_bytes, @now::timestamptz);

-- name: FinishDocumentUpload :execrows
UPDATE visitor_documents d
SET scan_status = @scan_status, uploaded_at = @now::timestamptz, checksum_sha256 = @checksum_sha256,
    deleted_at = sqlc.narg(deleted_at)::timestamptz,
    retention_until = @now::timestamptz + make_interval(days => s.document_retention_days)
FROM tenant_settings s
WHERE d.tenant_id = @tenant_id AND d.id = @id AND d.scan_status = 'awaiting_upload' AND d.deleted_at IS NULL
  AND s.tenant_id = d.tenant_id;

-- name: FinishDocumentScan :execrows
UPDATE visitor_documents SET scan_status = @scan_status, object_key = @object_key, deleted_at = sqlc.narg(deleted_at)::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND scan_status = 'quarantined' AND deleted_at IS NULL;

-- name: ReviewDocument :exec
UPDATE visitor_documents SET review_status = @review_status WHERE tenant_id = @tenant_id AND id = @id;

-- name: InsertDocumentReview :exec
INSERT INTO visitor_document_reviews (tenant_id, document_id, reviewer_user_id, decision, reason, created_at)
VALUES (@tenant_id, @document_id, @reviewer_user_id, @decision, @reason, @now::timestamptz);

-- name: ListDocumentReviews :many
SELECT r.document_id, r.decision, r.reason, r.created_at, u.display_name AS reviewer_name
FROM visitor_document_reviews r JOIN users u ON u.tenant_id = r.tenant_id AND u.id = r.reviewer_user_id
WHERE r.tenant_id = @tenant_id AND r.document_id = ANY (@document_ids::uuid[])
ORDER BY r.created_at, r.id;

-- name: MarkDocumentDeleted :execrows
UPDATE visitor_documents SET deleted_at = @now::timestamptz WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL;

-- name: ListDocuments :many
-- Without everywhere, only documents of visitors registered at the given places.
SELECT d.id, d.visitor_id::uuid AS visitor_id, v.full_name AS visitor_name, d.document_group_id, d.version, d.document_type,
       d.object_key, d.mime_type, d.file_size_bytes, d.scan_status, d.review_status, d.uploaded_at, d.retention_until,
       d.deleted_at, d.created_at, l.company_id, v.location_id,
       EXISTS (SELECT 1 FROM visitor_documents n
               WHERE n.tenant_id = d.tenant_id AND n.document_group_id = d.document_group_id
                 AND n.version > d.version AND n.scan_status = 'clean') AS replaced
FROM visitor_documents d
JOIN visitors v ON v.tenant_id = d.tenant_id AND v.id = d.visitor_id
LEFT JOIN locations l ON l.tenant_id = v.tenant_id AND l.id = v.location_id
WHERE d.tenant_id = @tenant_id
  AND (sqlc.narg(id)::uuid IS NULL OR d.id = sqlc.narg(id)::uuid)
  AND (sqlc.narg(visitor_id)::uuid IS NULL OR d.visitor_id = sqlc.narg(visitor_id)::uuid)
  AND (@everywhere::boolean OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
ORDER BY d.created_at DESC, d.id
LIMIT @page_size;

-- name: ListDocumentsToReview :many
-- The oldest first, and only the newest version of each.
SELECT d.id, d.visitor_id::uuid AS visitor_id, v.full_name AS visitor_name, d.version, d.document_type, d.mime_type,
       d.uploaded_at::timestamptz AS uploaded_at, l.name AS location_name
FROM visitor_documents d
JOIN visitors v ON v.tenant_id = d.tenant_id AND v.id = d.visitor_id
LEFT JOIN locations l ON l.tenant_id = v.tenant_id AND l.id = v.location_id
WHERE d.tenant_id = @tenant_id AND d.review_status = 'pending' AND d.scan_status = 'clean' AND d.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM visitor_documents n
                  WHERE n.tenant_id = d.tenant_id AND n.document_group_id = d.document_group_id
                    AND n.version > d.version AND n.scan_status = 'clean')
  AND (@everywhere::boolean OR l.id = ANY (@in_locations::uuid[]) OR l.company_id = ANY (@in_companies::uuid[]))
  AND (sqlc.narg(after_time)::timestamptz IS NULL
       OR (d.uploaded_at, d.id) > (sqlc.narg(after_time)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY d.uploaded_at, d.id
LIMIT @page_size;
