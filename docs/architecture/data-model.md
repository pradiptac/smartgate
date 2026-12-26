# Data model

74 tables, created by `backend/migrations`. The migrations are the reference; this page is
a map. Tables without an API yet are marked.

| Migration | Tables | API |
| --- | --- | --- |
| `00002` tenants and billing | tenants, settings, domains, plans, subscriptions, invoices | Settings, plan and use. No invoices |
| `00003` organization | companies, locations, buildings, floors, departments, employees, gates, desks | Yes, except desks |
| `00004` identity and access | users, sessions, MFA, roles, scopes, devices, contact challenges | Yes |
| `00005` visitors | visitors, contacts, documents, reviews, restrictions | Yes |
| `00006` bookings and passes | bookings, visitors on a booking, approvals, passes, templates | Yes |
| `00007` physical access | visit sessions, gate events, policies, gate hardware | Visits and events |
| `00008` platform services | audit, outbox, notifications, webhooks, privacy requests | Audit, outbox, inbox, email and push |
| `00009` organization rules | None. Adds floor status and the approver rule | Yes |
| `00010` visitor documents | None. Adds the owner of an upload and the rules below | Yes |
| `00011` booking rules | None. Adds the rules below and the order of the history | Yes |
| `00012` pass rules | None. Adds why a pass was withdrawn and the rules below | Yes |
| `00013` gate rules | None. Adds a permission, a hint for restricted contacts and the rules below | Yes |
| `00014` push | None. One push token for each session | Yes |
| `00015` notifications | emergency alerts. Adds a permission and the order of the log | Yes |
| `00016` reports | None. An index for reports about a period | Yes |
| `00017` subscriptions | copies of all records. Adds a permission, the size of photographs and a view of what a tenant uses | Yes |
| `00018` visitor deletion | Functions that say whether a visitor is still needed and which tenants to look at. Adds a permission and rights to delete | Yes |
| `00019` company sign-in | the directory of a tenant. Adds a permission. Linked accounts are in `user_identities` | Yes |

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
- A booking cannot become approved, rejected or expired without the matching decision, and
  every open request has a time at which it expires.
- A pass needs an approved booking and a person who has not come in yet. A booking cannot be
  moved or cancelled while one of its passes works
  ([ADR-0009](../decisions/ADR-0009-visitor-passes.md)).
- The file of a checked document cannot change, and a document cannot move to another
  visitor. Checks and reviews change only along the allowed paths.
- An entry needs a pass that was spent on it, an approved visit at that location, a checked
  identity, an open gate for entries and a visitor who is not blocked. It never changes
  afterwards, and a visit ends once ([ADR-0010](../decisions/ADR-0010-gates.md)).
- Once somebody has come in, a booking can only be completed, and only when nobody is inside.
- A rejection, a manual exit and an exception need a reason.
