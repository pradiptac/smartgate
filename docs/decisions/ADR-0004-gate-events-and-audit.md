# ADR-0004: Gate events and audit records

Status: accepted

- `gate_events.booking_id` and `pass_id` are nullable, because a denied scan of an
  unknown code has neither. A check constraint requires both, and a session, for
  `entry`, `exit` and `manual_exception`.
- Platform actions go to `platform_audit_logs`, which has no tenant policy and is
  not readable by the API role.
- Both audit tables and `gate_events` are append-only. The application roles hold
  only `SELECT` and `INSERT`, and a trigger rejects `UPDATE` and `DELETE` for every
  role, the owner included.
- Purging audit rows after a retention period is not possible yet, deliberately. It
  needs a decision on the period and its own reviewed procedure.
