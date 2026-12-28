# ADR-0015: Subscriptions, data export and dedicated deployments

Status: accepted. Plan limits and prices are samples until the product owner decides them.

## One place decides

`backend/internal/entitlement` reads the plan of a tenant and answers three questions: is there
room for one more, is a feature included, and may something new begin. Feature packages ask it in
the transaction of the change. The apps only show the answer.

A plan names every limit and feature. A name that is missing or unknown is refused when the plan is
saved, so that a typing error cannot turn into "no limit". Exceptions for one customer lie over
the plan.

| Limit | At the limit |
| --- | --- |
| Active employees, locations and gates, people at desks and gates | Nothing can be added. What there is keeps working |
| Visitors in a month, storage | Shown to the customer and in `provision usage`. Nothing stops |

A visitor is never turned away, or let in without a record, because of a bill. People at desks and
gates are those whose roles can scan passes or register visitors.

The count of visitors is written in the transaction of the entry, by month at the tenant. It
stays when old visits are deleted.

## When a subscription ends

The state follows from the dates and the status each time it is read, so no job has to run in time.

| State | When | Effect |
| --- | --- | --- |
| Trial, active | Until the end of the period | None |
| Grace | After the end, or while a bill is overdue, until the last day of grace | A notice for administrators |
| Ended | After the grace, or suspended or cancelled | Nobody can book visits or add employees, locations, gates and operators |

In every state people sign in, answer requests that are open, come in with a pass, leave, open the
emergency register, send alerts, read records, and take them out. Visitors only learn that the
organization takes no bookings online. **No program deletes anything because a subscription ended**, and
there is no command that does. Reception has to use a paper register for visitors without a booking.

A tenant without a subscription has no limits. That is meant for dedicated installations, so
`provision tenant` asks for a plan in every other case.

## A copy of all records

Administrators can prepare one at any time, also after the end (`tenant.export`). The worker writes
a ZIP with a CSV file for each kind of record, including contacts, which are encrypted in the
database. Identity documents and photographs are left out: they are the most harmful to lose, and are
kept for a short time only.

- An organization can ask three times a day, for one copy at a time.
- The other administrators are told at once, and the audit log records each request and download.
- A link works for a minute. The file is deleted after three days.

This differs from [reports](ADR-0014-reports.md), which are small enough to be the answer to one
request.

## Dedicated deployments

`deploy/dedicated` installs GatePass for one customer on one server, from the same images and with
the same migrations as the shared service. There is no other branch and no other build. The tenant has
the mode `dedicated`, and tenant isolation stays on. CI installs it from nothing, updates it, and
checks it from outside for every pull request.

The same installation can hold several customers of ours: `customer.sh` adds them with the mode `saas` and a plan. So
the service can begin on one server, and the programs do not change when it moves to more.

## Later

- Payments, invoices and self-service for plans. The tables exist. A provider has to be chosen first.
- `api_access` and `hardware_integrations` can be in a plan, but the product has neither yet, so the
  Plan page does not show them.
