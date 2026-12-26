# ADR-0019: Sign-in with company accounts

Status: accepted. Completes [ADR-0006](ADR-0006-authentication-and-rbac.md). The blueprint (5.2) asks for SSO in the
enterprise phase.

## What it does

A customer connects its Microsoft Entra directory or its Google Workspace. Its people then sign in to the administration
and reception apps with the account they have at work. We use OpenID Connect with an authorization code, PKCE and a
client secret. Passwords go on working.

The provider answers one question: who is this? GatePass still decides the rest.

- **Nobody gets an account by signing in.** Somebody has to have added them. An invited person can join this way
  and never chooses a password.
- **Roles come from GatePass**, never from groups of the directory.
- **Two-step sign-in stays** for the roles that need it. GatePass cannot rely on what a provider says about it.
- Suspended and inactive people stay out, and a locked account stays locked.

## Who is it?

Microsoft and Google both warn that an email address may change and may be given to somebody else. So the address counts
once: the first sign-in finds the person whose work email it is, and stores the permanent ID of the account
(`oid` at Microsoft, `sub` at Google) in `user_identities`, with the type `oidc`. After that only the ID counts. Another
account with the same address is refused until an administrator allows it on the page of the employee. A new work email in
GatePass forgets the account as well.

Refused are also guests of a Microsoft directory (`idp` is not `iss`), other directories (`tid`) and Google accounts
outside the domain (`hd`) or with an address that was not verified. All see the same answer. The audit log has the reason.

## How it runs

1. The app asks `POST /auth/company/start`. The answer has the address of the provider, and a cookie with state,
   nonce, PKCE verifier and tenant. It is encrypted, `HttpOnly`, `SameSite=Strict` and lasts 10 minutes. Nothing is stored
   on the server.
2. The provider sends the browser to `/company-sign-in` of the same app. The page takes the code out of the address bar
   and posts it to `/auth/company/finish`. A page and not the API receives it, because a strict cookie does not
   travel with a request that another site starts.
3. The API exchanges the code, checks the ID token, and opens a session exactly as after a password.

The code is in the address for a moment and can end up in the log of a proxy. It is of no use there: it works once, and
only with the secret, the verifier and the cookie.

## Decisions

- **Two providers with fixed addresses**, and no field for the address of another. A customer could otherwise make our
  server call addresses inside our network. Another provider needs a small change in `internal/oidc`.
- **A permission of its own**, `sign_in.manage`, only for administrators. Whoever sets the directory decides who gets
  in, which is more than changing the rules for visitors.
- The client secret is encrypted, is in no answer and no log, and is asked for again if anything else changes. The worker
  has no right to read the table.
- It is part of every plan. Making it a paid feature is a decision for the product owner.

## Not in this step

- The mobile apps. They need the browser of the phone, a link back into the app and a registration of their own.
- Forbidding passwords. It would lock out the mobile apps, and a customer whose secret has ended.
- Signing out of GatePass when somebody signs out at the provider, and removing people who left (SCIM).
- SAML. Both providers offer OpenID Connect.
