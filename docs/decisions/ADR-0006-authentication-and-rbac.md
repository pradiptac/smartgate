# ADR-0006: Authentication and authorization

Status: accepted

## Sessions and tokens

- Access tokens are JWTs that live for 10 minutes. They carry user, tenant and
  session IDs only. Roles are never in the token.
- Every request loads the session, user and grants from PostgreSQL. This costs two
  indexed queries and makes suspension, role changes and device revocation take effect on
  the next request.
- Refresh tokens are 256-bit random values, stored hashed and rotated on each use.
  Presenting a used one revokes the session, since either the client or a thief
  holds a stolen copy.
- Web clients receive the refresh token in an `HttpOnly`, `SameSite=Strict` cookie
  limited to the auth path and keep the access token in memory. Mobile clients
  receive it in the body and store it in the Keychain or Keystore.
- Login names a tenant, because one person may have accounts with several.

## MFA

A role can require MFA, and tenant administrator does. Login then creates a restricted
session that can only enrol or verify a factor. TOTP only for now. Recovery codes
and passkeys are later work; until then another administrator resets a lost factor.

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
`user.read`, `user.manage`, `settings.manage`, `emergency.read`.
