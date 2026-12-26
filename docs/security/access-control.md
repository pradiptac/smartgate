# Access control

A person has roles. A role is a set of permissions and is either tenant-wide or limited
to companies, locations, departments or gates. Handlers check permissions and never role
names. The backend decides; menus that hide a button are a convenience.

| Built-in role | Two-step sign-in | In short |
| --- | --- | --- |
| Administrator | Required | Every permission |
| HR administrator | | Employees, and reading visits |
| Reception | | Visitors, documents, bookings, passes, gate work |
| Security | | Gate work at assigned gates |
| Security supervisor | | Security, plus devices and entries and exits without a scan |
| Employee | | Own invitations and approvals |
| Auditor | | Reads everything, changes nothing |

The exact lists are in `backend/internal/rbac/permissions.go`. Tenants can add roles.

## Rules about managing access

- Nobody can create, edit, assign or remove a role with a permission they do not hold, or
  in a place they do not cover. Nobody can suspend or reset someone more powerful.
- Nobody can change their own roles or suspend themselves.
- Suspending a person, changing their roles or revoking a device ends the sessions
  involved. Changing what a role contains applies from the next request.
- Inviting, suspending or changing the sign-in address of an employee follows the same
  rule: nobody can do it to someone with more access than their own.
- Someone whose role is limited to a location sees every employee who works there, but can
  change only those who work nowhere else.
- Someone whose role is limited to a location registers visitors there, and sees only the
  visitors who were registered there or have a booking there. Mobile numbers and email addresses are complete only for people
  who may change the visitor.
- An invitation goes to one address, and only that address signs in. Changing it ends the
  person's sessions.
- Only the person to meet answers a request. Reception cannot, whatever its role covers. An
  administrator can answer in their place, has to say why, and is recorded as doing so.
- Moving a visit asks the person to meet again, unless they moved it themselves.
- The meeting employee sees whether identity was verified, never the document.
- Only administrators can delete the details of a visitor (`visitor.delete`).
- Only administrators can take out a copy of all records (`tenant.export`), and only with a role for the
  whole organization. The other administrators are told.
- Whoever has the link to a booking can follow, move and cancel it and add a document. They
  never see a contact or a document. Once the visit is approved they see the names on its passes.
- Whoever has the code of a pass sees that pass. The code cannot move or cancel the visit.
- Reception replaces, withdraws and prints passes at its own locations. Designs and the times
  at which passes work belong to administrators.
- Scanning needs three things: the permission, a role that covers the gate, and a device that was
  approved for that gate.
- Letting somebody in or out without a scan needs a permission of its own and a reason. It skips
  no other check.
- Reception and guards see that a visitor is restricted. Only administrators see why, and only they
  change the list.
- A phone that scans is locked when it was left alone, and is opened by whoever can unlock the phone.
- Push messages go to a session, and end with it. They name nobody, except that an emergency alert
  shows its text.
- Sending an emergency alert needs a permission of its own, at that location. Administrators and
  security supervisors have it.
- Reading reports and taking them out as a file are two permissions. By default only administrators
  have the second. Every file is in the audit log ([ADR-0014](../decisions/ADR-0014-reports.md)).
- Company accounts are set up with a permission of its own (`sign_in.manage`), which only administrators
  have: whoever controls the directory decides who gets in. A company account says who somebody is, never
  what they may do, and does not replace two-step sign-in ([ADR-0019](../decisions/ADR-0019-company-accounts.md)).
- The log of messages shows neither recipients nor texts.
- An employee sees which of their own visitors are inside.
- Every change is in the audit log with who, what, before and after.
