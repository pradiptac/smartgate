# Data model

73 tables, created by `backend/migrations`. The migrations are the reference; this page is
a map. Tables without an API yet are marked.

| Migration | Tables | API |
| --- | --- | --- |
| `00002` tenants and billing | tenants, settings, domains, plans, subscriptions, invoices | Public settings only |
| `00003` organization | companies, locations, buildings, floors, departments, employees, gates, desks | Yes, except gates and desks |
| `00004` identity and access | users, sessions, MFA, roles, scopes, devices, contact challenges | Yes |
| `00005` visitors | visitors, contacts, documents, reviews, restrictions | Phase 3 |
| `00006` bookings and passes | bookings, visitors on a booking, approvals, passes, templates | Phases 4 and 5 |
| `00007` physical access | visit sessions, gate events, policies, gate hardware | Phase 6 |
| `00008` platform services | audit, outbox, notifications, webhooks, privacy requests | Audit, outbox and email |
| `00009` organization rules | None. Adds floor status and the approver rule | Yes |

## Rules that the database itself enforces

- Rows of another tenant are invisible, and no foreign key can point to one
  ([ADR-0002](../decisions/ADR-0002-tenant-isolation.md)).
- A person on a booking has at most one active pass and one open visit
  ([ADR-0003](../decisions/ADR-0003-pass-and-session-per-person.md)).
- Bookings, passes and visits change only along the allowed status paths.
- Audit logs and gate events cannot be changed or deleted
  ([ADR-0004](../decisions/ADR-0004-gate-events-and-audit.md)).
- Only the active employee a visitor asked to meet can approve the booking. An override is
  the exception and is recorded as one.
- A rejection, a manual exit and an exception need a reason.
