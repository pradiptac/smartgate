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
| Security supervisor | | Security, plus devices and manual exits |
| Employee | | Own invitations and approvals |
| Auditor | | Reads everything, changes nothing |

The exact lists are in `backend/internal/rbac/permissions.go`. Tenants can add roles.

## Rules about managing access

- Nobody can create, edit, assign or remove a role with a permission they do not hold, or
  in a place they do not cover. Nobody can suspend or reset someone more powerful.
- Nobody can change their own roles or suspend themselves.
- Suspending a person, changing their roles or revoking a device ends the sessions
  involved. Changing what a role contains applies from the next request.
- Every change is in the audit log with who, what, before and after.
