-- name: InsertDevice :one
INSERT INTO registered_devices (tenant_id, location_id, name, platform, credential_hash, registered_by)
VALUES (@tenant_id, @location_id, @name, @platform, @credential_hash, @registered_by)
RETURNING id;

-- name: FindDeviceByCredential :one
SELECT id FROM registered_devices
WHERE tenant_id = @tenant_id AND credential_hash = @credential_hash AND status <> 'revoked';

-- name: LockDevice :one
SELECT d.id, d.name, d.platform, d.status, d.location_id, l.company_id
FROM registered_devices d
JOIN locations l ON l.tenant_id = d.tenant_id AND l.id = d.location_id
WHERE d.tenant_id = @tenant_id AND d.id = @id
FOR UPDATE OF d;

-- name: ListDevices :many
SELECT d.id, d.name, d.platform, d.status, d.location_id, l.company_id, l.name AS location_name,
       u.display_name AS registered_by, d.created_at, d.last_seen_at,
       coalesce((SELECT array_agg(a.gate_id ORDER BY a.gate_id) FROM gate_device_assignments a
                 WHERE a.tenant_id = d.tenant_id AND a.device_id = d.id), '{}')::uuid[] AS gate_ids
FROM registered_devices d
JOIN locations l ON l.tenant_id = d.tenant_id AND l.id = d.location_id
JOIN users u ON u.tenant_id = d.tenant_id AND u.id = d.registered_by
WHERE d.tenant_id = @tenant_id
ORDER BY d.created_at DESC, d.id;

-- name: ApproveDevice :exec
UPDATE registered_devices SET status = 'active', approved_by = @actor::uuid, approved_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id;

-- name: RevokeDevice :exec
UPDATE registered_devices SET status = 'revoked', revoked_by = @actor::uuid, revoked_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteDeviceGates :exec
DELETE FROM gate_device_assignments WHERE tenant_id = @tenant_id AND device_id = @device_id;

-- name: InsertDeviceGate :exec
INSERT INTO gate_device_assignments (tenant_id, device_id, gate_id, assigned_by)
VALUES (@tenant_id, @device_id, @gate_id, @assigned_by);
