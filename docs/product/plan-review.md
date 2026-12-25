# Blueprint review and repository assessment

Reviewed: `docs/product/blueprint.md` v1.0, 25 December 2026.

## Repository assessment

The repository was empty: no commits, files, CI or conventions. Nothing had to be
preserved and nothing conflicts with the blueprint. The repository is called
`smartgate` and the product GatePass 360; code uses the product name `gatepass`,
and the Go module path follows the repository.

| Tool | Version | Pinned in |
| --- | --- | --- |
| Go | 1.27 | `backend/go.mod` |
| Node | 24 LTS (22.13 minimum) | `package.json` `engines`, `.nvmrc` |
| pnpm | 10.28 | `package.json` `packageManager` |
| PostgreSQL | 16 | `compose.yaml`, CI |
| Redis | 7 | `compose.yaml`, CI |

## Verdict

The architecture is sound and is adopted as written: modular monolith, PostgreSQL
as the only source of truth, RLS as a second barrier, validation kept apart from
authorization. The estimates add up (23 weeks against a stated 22 to 24).

The points below are places where the blueprint contradicts itself or where its
reference SQL cannot support a rule it states elsewhere. Rule 24 asks for an ADR
in such cases.

### Contradictions that changed the design

| # | Blueprint says | Problem | Resolution |
| --- | --- | --- | --- |
| 1 | One open visit per booking (7.2, 9.4) and accompanying visitors (3.4) | A booking for three people could only ever show one of them inside. **The evacuation register would be short two people.** | Pass and visit session belong to a person on a booking. [ADR-0003](../decisions/ADR-0003-pass-and-session-per-person.md) |
| 2 | Gate events record every scan (18.1), but `booking_id` and `pass_id` are `NOT NULL` (9.4) | Forged and unknown QR codes could not be recorded | Nullable on denials, required on entry and exit. [ADR-0004](../decisions/ADR-0004-gate-events-and-audit.md) |
| 3 | Booking to pass is one-to-zero-or-one (9.3), but reissue revokes the old pass (3.5) | Reissue needs history | Many passes, at most one active per person. ADR-0003 |
| 4 | Raw tokens are never stored (7.1), but an outbox worker delivers them (15) | The outbox row would hold the raw token or OTP | Secrets in the outbox are encrypted and erased on delivery. [ADR-0005](../decisions/ADR-0005-secrets-in-the-outbox.md) |
| 5 | Every query runs in a tenant context (4.1), but workers serve all tenants | The worker could not see pending jobs | Dedicated worker role that crosses tenants on the outbox table only. [ADR-0002](../decisions/ADR-0002-tenant-isolation.md) |
| 6 | `audit_logs.tenant_id` is `NOT NULL`, but platform actions are audited (3.1) | Tenant creation and support access have nowhere to go | Separate `platform_audit_logs`. ADR-0004 |
| 7 | Tenant admin may override an approval (8.1) | No such permission in the namespace (8) | Added `booking.approve.override` and the other missing ones. [ADR-0006](../decisions/ADR-0006-authentication-and-rbac.md) |
| 8 | Contact verification is at both `/auth/visitor/challenge` (11.1) and `/public/{slug}/visitor-challenge` (11.2) | Two contracts for one operation | Kept 11.1 |
| 9 | OpenAPI lives in `backend/api/` (10.1) and `docs/api/` (24.2) | Two sources drift | `backend/api/openapi.yaml` is the only copy |
| 10 | `registered_devices` and `gate_devices` both appear (9.2) without a definition | Ambiguous | The first is a phone or browser that signs in; the second is a peripheral at a gate |
| 11 | A supervisor may authorize an exception (6.5), but not which checks it may skip, and no permission for it (8) | An exception could let in anybody | It replaces the scan and no other check. Added `gate.exception.authorize`. [ADR-0010](../decisions/ADR-0010-gates.md) |
| 12 | Who is inside is at both `/reception/visitors/inside` (11.4) and `/gate/current-inside` (11.5) | Two contracts for one list | Kept the second. Reception may read it too |
| 13 | Reports are part of the admin portal (Prompt 9), and their API comes with Prompt 14 | Screens without data | Reports get their screens together with the API, in Phase 8 |
| 14 | 13.1 lists packages for sign-in, schemas and utilities | Three packages with little in them | The API client holds session and types; `visits` holds what web and mobile apps say about a visit |

### Missing from the blueprint, added when the phase arrives

- Upload completion endpoint. 11.8 requires completion verification; 11.2 only presigns.
- Update and deactivate endpoints for every admin resource. 11.6 lists only GET and POST.
  Added for the organization and employees in Phase 2.
- Endpoints for floors, invitations, password reset, session management and role assignment.
- `/reception/passes/{id}/issue` cannot take a pass ID for a first issue. It should take a booking.

### Changed in practice

- MinIO no longer publishes images to Docker Hub. VersityGW takes its place in development
  ([ADR-0007](../decisions/ADR-0007-files-and-scanning.md)).

### Decisions by the product owner

Decided on 25 December 2026: the product owner accepted the default for each question.

| Question | Decision | Takes effect |
| --- | --- | --- |
| May a visitor leave for lunch and return on the same pass? | No. One entry per pass, as 7.2 states | Phase 5 |
| Does an ID verified last month count for a new visit? | No. Review is per booking | Phase 3 |
| Is the emergency register part of the MVP? 23.1 defers it to Enterprise | Yes. It is a life-safety feature and one query on data the MVP already has | Phase 6 |
| Which SMS provider? | None yet. Messages go to the development mailbox | Before the pilot |
| How long are audit records and ID documents kept? | Documents 90 days. Audit records are kept | Phase 3 |

Two of these still need work outside this repository. SMS to Indian numbers needs a provider
and DLT-registered sender IDs and templates, which take lead time. The retention periods need
legal review before real identity documents are stored.
