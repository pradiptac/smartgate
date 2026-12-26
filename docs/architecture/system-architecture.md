# System architecture

What exists after Phase 9. The target is blueprint sections 4, 10, 12 and 13; the reasons
are in the [decision records](../decisions).

```text
 admin-web   reception-web   visitor-pwa        employee-mobile  security-mobile
     \             |            /                       \            /
      each proxies /api/v1 to the API                     HTTPS
                    \                                     /
                     +--------------- api ---------------+
                                    /   \
                          PostgreSQL     Redis (rate limits only)
                                |
                              worker ---- SMTP, SMS provider, Expo push, ClamAV
```

- **PostgreSQL is the only source of truth.** If Redis is down, each API process counts
  rate limits in memory, so limits stay in force but are per process.
- **Files** are in a private S3-compatible bucket. Browsers send and load them there directly,
  with links that the API signs ([ADR-0007](../decisions/ADR-0007-files-and-scanning.md)).
- **`api`** is stateless. **`worker`** claims events from `outbox_events` with a lease, so
  several can run and a crashed one loses nothing. A message goes out at least once,
  unless it expires or fails eight times ([ADR-0013](../decisions/ADR-0013-notifications.md)). A message for somebody with an account is also kept
  in their inbox. Four loops send only emergency alerts, one
  sends the other messages, one checks and deletes files, and one prepares copies of all records, so a scan never delays a sign-in code. Reminders, the
  expiry of requests and the end of a visit are events with a time, not nightly jobs.
- **`migrate`** and **`provision`** run when needed, with their own database logins.

## Backend

One module, one package per feature under `backend/internal`. A feature package holds its
rules and its handlers and calls sqlc queries inside `database.DB.InTenant`, which opens a
transaction and sets the tenant. Business changes, their audit entry and their outbox
events are written in that same transaction.

`internal/gate` decides who comes in and goes out ([ADR-0010](../decisions/ADR-0010-gates.md)).
Nothing it needs for a decision is cached: pass, visit, device and restrictions are read from
PostgreSQL for every scan.

`internal/entitlement` decides what a subscription allows, for every other package
([ADR-0015](../decisions/ADR-0015-subscriptions-and-dedicated.md)).

`internal/privacy` deletes visitors who are no longer needed. `internal/metrics` counts and times what
happens, for [monitoring](../operations/monitoring.md), and `internal/mobileapp` turns away old apps
([ADR-0016](../decisions/ADR-0016-operations.md)).

`internal/paper` draws passes and cards as PDF and SVG. It turns text into outlines with the
fonts it carries, so names in Indian scripts look right on every printer.

Every request passes, in order: request ID and client address, panic recovery, security
headers, authentication, permission and scope check, handler. Errors have one shape and
carry the request ID that appears in the logs.

## Web apps

| Package | Holds |
| --- | --- |
| `packages/api-client` | Types generated from `openapi.yaml`, error handling, the session |
| `packages/visits` | Words and times of a visit, and what a scan means. Shared with the mobile apps |
| `packages/language` | Hindi texts, by their English ones ([ADR-0017](../decisions/ADR-0017-languages.md)). Shared with the mobile apps |
| `packages/web-ui` | Sign-in, page header and navigation, account page, form controls, uploads, times at a location, codes, list of passes, restriction list, the parts and the theme ([ADR-0018](../decisions/ADR-0018-look-of-the-web-apps.md)), security headers. `desk` holds whole screens that reception and administration share ([ADR-0011](../decisions/ADR-0011-portals-and-visitor-app.md)) |
| `packages/design-tokens` | Colours shared with the mobile apps |

- The access token lives in memory. After a reload the session is renewed from the
  cookie, one browser tab at a time.
- `src/proxy.ts` adds a content security policy with a new nonce for each page. Pages are
  therefore rendered per request and cannot be cached by a CDN; static files can. Only apps
  that handle files may connect to the storage.
- A visitor follows a booking at `/{tenant}/booking#{token}`. The token is behind the `#`, so
  the web server never sees it ([ADR-0008](../decisions/ADR-0008-booking-and-approval.md)).
  A pass is at `/p#{token}`, which is also what its code says
  ([ADR-0009](../decisions/ADR-0009-visitor-passes.md)).
- Times of a visit are entered and shown as clocks show them at the location, wherever the
  reader is.
- The service worker of the visitor app keeps one page for when there is no connection, and
  nothing else.
- Forms that edit records in `admin-web` use React Hook Form and Zod. The server checks
  everything again, and its errors appear beside the field. Sign-in forms use native
  validation, which keeps the visitor page small.

## Mobile apps

Expo Router apps that share `packages/api-client` and `packages/mobile-ui`. Permission
models and navigation stay separate, as blueprint 13.1 asks. The refresh token is in the
Keychain or Keystore, readable only while the phone is unlocked and never backed up.
Losing the network does not sign anybody out.

The employee app gets push messages that name nobody. The security app keeps a scanned code
in memory only and leaves every decision to the server. The reasons are in
[ADR-0012](../decisions/ADR-0012-mobile-apps.md). Both can be built for a browser, which only the
tests use.
