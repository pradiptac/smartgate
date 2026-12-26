-- name: InsertDataExport :exec
INSERT INTO data_exports (id, tenant_id, requested_by, object_key, created_at)
VALUES (@id, @tenant_id, @requested_by, @object_key, @now::timestamptz);

-- name: ListDataExports :many
SELECT x.id, x.status, x.file_size_bytes, x.expires_at, x.created_at, u.display_name AS requested_by
FROM data_exports x JOIN users u ON u.tenant_id = x.tenant_id AND u.id = x.requested_by
WHERE x.tenant_id = @tenant_id ORDER BY x.created_at DESC, x.id LIMIT 20;

-- name: GetDataExport :one
SELECT id, requested_by, status, object_key, expires_at, created_at FROM data_exports WHERE tenant_id = @tenant_id AND id = @id;

-- name: FinishDataExport :execrows
UPDATE data_exports SET status = @status, file_size_bytes = @file_size_bytes, expires_at = @expires_at
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending';

-- name: DropDataExport :execrows
UPDATE data_exports SET status = 'deleted' WHERE tenant_id = @tenant_id AND id = @id AND status = 'ready';

-- name: ListExportWatchers :many
-- Everybody who may take out all records hears when somebody does.
SELECT DISTINCT u.id FROM users u
JOIN user_roles ur ON ur.tenant_id = u.tenant_id AND ur.user_id = u.id AND ur.scope_mode = 'tenant'
JOIN role_permissions rp ON rp.tenant_id = ur.tenant_id AND rp.role_id = ur.role_id AND rp.permission_key = 'tenant.export'
WHERE u.tenant_id = @tenant_id AND u.status = 'active';

-- name: ListExportContacts :many
SELECT id, visitor_id, contact_type, encrypted_value, verified_at, is_primary FROM visitor_contacts
WHERE tenant_id = @tenant_id AND id > @after ORDER BY id LIMIT @page_size;

-- name: ListExportRows :many
-- Each branch names its columns, so that no hash, key or secret can slip into a copy.
(SELECT c.id, json_build_object('id', c.id, 'name', c.name, 'legal_name', c.legal_name, 'status', c.status, 'created_at', c.created_at)::text AS line
 FROM companies c WHERE @dataset::text = 'companies' AND c.tenant_id = @tenant_id AND c.id > @after ORDER BY c.id LIMIT @page_size)
UNION ALL
(SELECT l.id, json_build_object('id', l.id, 'company_id', l.company_id, 'name', l.name, 'code', l.code, 'timezone', l.timezone, 'address', l.address, 'status', l.status, 'created_at', l.created_at)::text
 FROM locations l WHERE @dataset::text = 'locations' AND l.tenant_id = @tenant_id AND l.id > @after ORDER BY l.id LIMIT @page_size)
UNION ALL
(SELECT d.id, json_build_object('id', d.id, 'company_id', d.company_id, 'name', d.name, 'code', d.code, 'status', d.status, 'created_at', d.created_at)::text
 FROM departments d WHERE @dataset::text = 'departments' AND d.tenant_id = @tenant_id AND d.id > @after ORDER BY d.id LIMIT @page_size)
UNION ALL
(SELECT g.id, json_build_object('id', g.id, 'location_id', g.location_id, 'name', g.name, 'gate_type', g.gate_type, 'is_active', g.is_active)::text
 FROM gates g WHERE @dataset::text = 'gates' AND g.tenant_id = @tenant_id AND g.id > @after ORDER BY g.id LIMIT @page_size)
UNION ALL
(SELECT e.id, json_build_object('id', e.id, 'company_id', e.company_id, 'department_id', e.department_id, 'employee_code', e.employee_code, 'full_name', e.full_name, 'designation', e.designation, 'work_email', e.work_email, 'work_mobile', e.work_mobile, 'accepts_visitors', e.accepts_visitors, 'status', e.status, 'created_at', e.created_at)::text
 FROM employees e WHERE @dataset::text = 'employees' AND e.tenant_id = @tenant_id AND e.id > @after ORDER BY e.id LIMIT @page_size)
UNION ALL
(SELECT u.id, json_build_object('id', u.id, 'employee_id', u.employee_id, 'name', u.display_name, 'status', u.status,
        'roles', (SELECT string_agg(r.name, ', ' ORDER BY r.name) FROM user_roles ur JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id WHERE ur.tenant_id = u.tenant_id AND ur.user_id = u.id),
        'created_at', u.created_at)::text
 FROM users u WHERE @dataset::text = 'accounts' AND u.tenant_id = @tenant_id AND u.id > @after ORDER BY u.id LIMIT @page_size)
UNION ALL
(SELECT v.id, json_build_object('id', v.id, 'full_name', v.full_name, 'organization', o.name, 'status', v.status, 'created_at', v.created_at)::text
 FROM visitors v LEFT JOIN visitor_organizations o ON o.tenant_id = v.tenant_id AND o.id = v.organization_id
 WHERE @dataset::text = 'visitors' AND v.tenant_id = @tenant_id AND v.id > @after ORDER BY v.id LIMIT @page_size)
UNION ALL
(SELECT r.id, json_build_object('id', r.id, 'visitor_id', r.visitor_id, 'type', r.restriction_type, 'reason', r.reason, 'created_by', r.created_by, 'starts_at', r.starts_at, 'ends_at', r.ends_at, 'lifted_at', r.lifted_at, 'lifted_by', r.lifted_by)::text
 FROM visitor_restrictions r WHERE @dataset::text = 'restrictions' AND r.tenant_id = @tenant_id AND r.id > @after ORDER BY r.id LIMIT @page_size)
UNION ALL
(SELECT n.id, json_build_object('id', n.id, 'visitor_id', n.visitor_id, 'booking_id', n.booking_id, 'purpose', n.purpose, 'notice_version', n.notice_version, 'given_at', n.given_at, 'withdrawn_at', n.withdrawn_at)::text
 FROM consent_records n WHERE @dataset::text = 'consents' AND n.tenant_id = @tenant_id AND n.id > @after ORDER BY n.id LIMIT @page_size)
UNION ALL
(SELECT b.id, json_build_object('id', b.id, 'visitor_id', b.visitor_id, 'employee_id', b.employee_id, 'location_id', b.location_id, 'type_of_visit', k.name, 'source', b.source, 'purpose', b.purpose, 'notes', b.notes, 'scheduled_start', b.scheduled_start, 'scheduled_end', b.scheduled_end, 'status', b.status, 'created_by', b.created_by, 'submitted_at', b.submitted_at, 'decided_at', b.decided_at)::text
 FROM visitor_bookings b LEFT JOIN visitor_categories k ON k.tenant_id = b.tenant_id AND k.id = b.category_id
 WHERE @dataset::text = 'bookings' AND b.tenant_id = @tenant_id AND b.id > @after ORDER BY b.id LIMIT @page_size)
UNION ALL
(SELECT bv.id, json_build_object('id', bv.id, 'booking_id', bv.booking_id, 'visitor_id', bv.visitor_id, 'is_primary', bv.is_primary, 'identity_review_status', bv.identity_review_status, 'identity_reviewed_at', bv.identity_reviewed_at, 'identity_reviewed_by', bv.identity_reviewed_by)::text
 FROM booking_visitors bv WHERE @dataset::text = 'booking_visitors' AND bv.tenant_id = @tenant_id AND bv.id > @after ORDER BY bv.id LIMIT @page_size)
UNION ALL
(SELECT f.id, json_build_object('id', f.id, 'visitor_id', f.visitor_id, 'document_type', f.document_type, 'review_status', f.review_status, 'uploaded_at', f.uploaded_at, 'deleted_at', f.deleted_at)::text
 FROM visitor_documents f WHERE @dataset::text = 'documents' AND f.tenant_id = @tenant_id AND f.id > @after ORDER BY f.id LIMIT @page_size)
UNION ALL
(SELECT p.id, json_build_object('id', p.id, 'booking_id', p.booking_id, 'booking_visitor_id', p.booking_visitor_id, 'pass_number', p.pass_number, 'status', p.status, 'valid_from', p.valid_from, 'valid_until', p.valid_until, 'revoked_at', p.revoked_at, 'revoke_reason', p.revoke_reason, 'created_at', p.created_at)::text
 FROM visitor_passes p WHERE @dataset::text = 'passes' AND p.tenant_id = @tenant_id AND p.id > @after ORDER BY p.id LIMIT @page_size)
UNION ALL
(SELECT s.id, json_build_object('id', s.id, 'booking_id', s.booking_id, 'booking_visitor_id', s.booking_visitor_id, 'pass_id', s.pass_id, 'location_id', s.location_id, 'status', s.status, 'checked_in_at', s.checked_in_at, 'checked_in_gate_id', s.checked_in_gate_id, 'checked_out_at', s.checked_out_at, 'checked_out_gate_id', s.checked_out_gate_id, 'closed_reason', s.closed_reason)::text
 FROM visit_sessions s WHERE @dataset::text = 'visits' AND s.tenant_id = @tenant_id AND s.id > @after ORDER BY s.id LIMIT @page_size)
UNION ALL
(SELECT ge.id, json_build_object('id', ge.id, 'occurred_at', ge.occurred_at, 'event_type', ge.event_type, 'direction', ge.direction, 'decision_code', ge.decision_code, 'visit_id', ge.visit_session_id, 'booking_id', ge.booking_id, 'pass_id', ge.pass_id, 'gate_id', ge.gate_id, 'operator_user_id', ge.operator_user_id, 'reason', ge.reason)::text
 FROM gate_events ge WHERE @dataset::text = 'gate_events' AND ge.tenant_id = @tenant_id AND ge.id > @after ORDER BY ge.id LIMIT @page_size)
UNION ALL
(SELECT ea.id, json_build_object('id', ea.id, 'created_at', ea.created_at, 'location_id', ea.location_id, 'kind', ea.kind, 'message', ea.message, 'sent_by', ea.sent_by, 'staff', ea.staff, 'visitors', ea.visitors)::text
 FROM emergency_alerts ea WHERE @dataset::text = 'emergency_alerts' AND ea.tenant_id = @tenant_id AND ea.id > @after ORDER BY ea.id LIMIT @page_size)
UNION ALL
(SELECT a.id, json_build_object('id', a.id, 'created_at', a.created_at, 'actor_type', a.actor_type, 'actor_user_id', a.actor_user_id, 'action', a.action, 'resource_type', a.resource_type, 'resource_id', a.resource_id, 'before', a.before_data, 'after', a.after_data)::text
 FROM audit_logs a WHERE @dataset::text = 'audit_log' AND a.tenant_id = @tenant_id AND a.id > @after ORDER BY a.id LIMIT @page_size);
