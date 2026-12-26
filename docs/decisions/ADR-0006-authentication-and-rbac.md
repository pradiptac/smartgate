# ADR-0006: Authentication and authorization

Status: accepted

## Sessions and tokens

- Access tokens are JWTs that live for 10 minutes. They carry user, tenant and
  session IDs only. Roles are never in the token.
- Every request loads the session, user and grants from PostgreSQL. This costs a few
  indexed queries and makes suspension, role changes and device revocation take effect on
  the next request.
- Refresh tokens are 256-bit random values, stored hashed and rotated on each use.
  Presenting a used one revokes the session, since either the client or a thief
  holds a stolen copy. For 10 seconds after use the old token is still accepted, because
  a phone can lose the answer on a bad connection and browser tabs can renew at once.
- Web clients receive the refresh token in an `HttpOnly`, `SameSite=Strict` cookie
  limited to the auth path and keep the access token in memory. Mobile clients
  receive it in the body and store it in the Keychain or Keystore.
- Requests that use the cookie must send the header `X-GatePass-Client: web`, which
  another site cannot add. The web apps proxy `/api/v1` through their own origin, so the
  cookie is first-party.
- Sessions end after 12 hours on the web (2 idle), 30 days in the employee app (14 idle)
  and 12 hours in the security app (4 idle).
- Ten wrong passwords or codes lock an account for 15 minutes.
- Login names a tenant, because one person may have accounts with several.

## MFA

A role can require MFA, and tenant administrator does. Login then creates a restricted
session that can only enrol or verify a factor. `/auth/mfa/enroll` replaces the blueprint's `/auth/mfa/challenge`,
because an authenticator app needs no challenge from the server. TOTP only for now. Recovery codes
and passkeys are later work; until then another administrator resets a lost factor.

Company accounts are another first step beside the password: [ADR-0019](ADR-0019-company-accounts.md).

## Permissions

- Handlers check permission strings, never role names. The catalogue is in
  `internal/rbac` and a test keeps it equal to the database.
- A role assignment is either tenant-wide or restricted to listed companies,
  locations, departments or gates. A restricted assignment with an empty list grants
  nothing, so a missing row never widens access.
- Nobody can create or assign a role holding a permission they lack, assign beyond
  their own scope, or change their own roles.

Added to the blueprint's list: `booking.approve.override`, `booking.update`,
`visitor.update`, `visitor.restrict`, `gate.manage`, `gate.event.read`,
`organization.read`, `organization.manage`, `device.register`, `role.read`,
`user.read`, `user.manage`, `settings.manage`, `emergency.read`, `booking.read.own`,
`pass.read`, `pass.template.manage`.
