# ADR-0002: Tenant isolation and database roles

Status: accepted

## Decision

Isolation is enforced three times: the tenant comes from a signed token, every
query filters by `tenant_id`, and PostgreSQL RLS filters again. Composite foreign
keys `(tenant_id, x_id)` stop a row from referring to another tenant's row even if
all three failed.

| Role | Used by | Sees |
| --- | --- | --- |
| `gatepass_owner` (or the database owner) | Migrations only | Everything. Owns the tables, so it is exempt from RLS |
| `gatepass_app` | API | Rows of the tenant set by `SET LOCAL app.tenant_id` |
| `gatepass_worker` | Worker | The same, plus every row of `outbox_events` |
| `gatepass_platform` | Provisioning and SaaS administration | Tenants and billing across tenants. No grant on visitor, booking, pass or gate tables |

These are `NOLOGIN` group roles. Each deployment creates its own login users and
grants them one group, so no password appears in a migration.

A tenant table is set up by calling `app.protect_tenant_table(table, privileges)`.
A test fails if any table with a `tenant_id` column lacks RLS or a policy.

## Requests that arrive before the tenant is known

- **Login and visitor pages** carry the tenant slug. `app.resolve_tenant(slug)` is a
  `SECURITY DEFINER` function that returns only ID, name, status and time zone. The slug
  only selects where credentials are checked; it grants nothing.
- **Refresh tokens** contain the tenant ID as a prefix. The hash covers the whole
  string, so changing the prefix makes the token unknown.
- **Links to bookings and pass tokens** begin with the tenant ID in the same way. It is random
  and names nobody ([ADR-0009](ADR-0009-visitor-passes.md)).

## Consequences

Without a tenant context a query returns no rows, so a forgotten `SET LOCAL` shows
as missing data and not as a leak. Connection pools in transaction mode are safe.
