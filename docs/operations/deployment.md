# Deployment

The backend image is built and starts, and the development setup has been run from an
empty database. **No production environment exists yet.** There are two ways on one server: for
[one customer](dedicated.md) and for [several](several-customers.md), where the service begins. This page is for
later, when one server is not enough.

## What the shared service needs

| Part | Needs |
| --- | --- |
| `/api` | Two copies or more behind a load balancer that checks `/readyz`. No disk |
| `/worker` | Two copies, which share the work. No public address |
| Three web apps | Two copies each. The only parts besides the API, for phones, that the internet reaches |
| PostgreSQL 16 | Managed, in two zones, with [continuous backup](backup-recovery.md), encrypted, reachable by the programs only |
| Redis 7 | Small, without disk. May be lost |
| Bucket | S3 or alike, private and encrypted |
| ClamAV | 2 GB of memory, reachable by the worker only |
| Prometheus, Grafana, Alertmanager | From [deploy/monitoring](../../deploy/monitoring), with the addresses changed in `prometheus.yaml` |

Use separate accounts, databases, buckets and keys for staging and production, and **only invented
people on staging**. In India, choose a region in the country if customers ask where data is. Every release follows the
[release checklist](release.md).

## Database logins

Migrations create three group roles without passwords. Create one login for each program:

```sql
CREATE ROLE gatepass_api LOGIN PASSWORD '...' IN ROLE gatepass_app;
CREATE ROLE gatepass_jobs LOGIN PASSWORD '...' IN ROLE gatepass_worker;
CREATE ROLE gatepass_ops LOGIN PASSWORD '...' IN ROLE gatepass_platform;
```

The login that runs migrations owns the tables and is exempt from tenant isolation. The
API and worker refuse to start with it.

## File storage and malware scanner

- Create a private bucket that encrypts what it stores and blocks public access. Turn off
  versioning, or give old versions a short life: otherwise deleted documents live on.
- The access key needs to read, write and delete objects in that bucket, and nothing else.
- `provision storage` lets the web apps in `GATEPASS_UPLOAD_ORIGINS` upload. It creates the
  bucket if there is none. It needs the right to change the bucket's CORS rules, so run it
  with another key than the one the API uses.
- Run ClamAV where only the worker reaches it: it has no password. Give it 2 GB of memory
  and access to its signature updates.

## Order

1. Run `/migrate up` as a one-off job. Two at once are safe: one waits.
2. Start `/api` and `/worker` from the same image.
3. Start the web apps, built with [web.Dockerfile](../../deploy/web.Dockerfile), with `GATEPASS_API_ORIGIN` set to the API's internal address and
   `GATEPASS_STORAGE_ORIGIN` set to where browsers reach the files. For Amazon
   S3 that is `https://<bucket>.s3.<region>.amazonaws.com`.
4. Save the plans: `/provision plans plans.json`, in the form of
   [plans.example.json](../../backend/cmd/provision/plans.example.json). Its limits are samples.
5. Create a customer with a trial: `/provision tenant -slug acme -name "Acme" -plan starter
   -admin-name "..." -admin-email "..."`.

## Company accounts

Customers set up Microsoft or Google themselves, in the settings of the administration app
([ADR-0019](../decisions/ADR-0019-company-accounts.md)). The installation needs:

- `GATEPASS_ADMIN_WEB_URL` and `GATEPASS_RECEPTION_WEB_URL`, the public addresses of the two apps, without a slash at
  the end. People are sent back there.
- A way out from the API over HTTPS to `login.microsoftonline.com`, or to `oauth2.googleapis.com` and
  `www.googleapis.com`. A customer in a national cloud of Microsoft needs `GATEPASS_MICROSOFT_LOGIN_URL`,
  which counts for the whole installation.

What the IT of the customer does:

1. **Microsoft**, in the Entra admin centre: register an application for accounts in this directory only, platform
   *Web*, with both redirect addresses that the settings show. Create a client secret. Enter the directory ID, the
   application ID and the *value* of the secret in GatePass. No more rights than to sign in and read the
   own profile are needed. *Assignment required* on the application limits who can use it.
   **Google**, in the Cloud console: an OAuth consent screen of the type *Internal*, then an OAuth client of the type
   *Web application* with both redirect addresses. Enter the domain, the client ID and the secret.
2. Compare the sign-in names with the work emails in GatePass. They have to be the same. For Microsoft that is the
   user principal name, which can differ from the mail address.
3. Sign out and try it. Note when the secret ends: then nobody gets in with a company account until a new one is entered.

## Subscriptions

```sh
/provision subscription -slug acme -plan business -until 2027-12-31   # start, change or renew
/provision subscription -slug acme -set max_gates=12                   # an exception
/provision subscription -slug acme -status past_due                    # a bill is overdue
/provision usage                                                       # one line for each customer
```

What each state does is in [ADR-0015](../decisions/ADR-0015-subscriptions-and-dedicated.md). Nothing
deletes records when a subscription ends. A customer on their own server: [dedicated.md](dedicated.md).

## Mobile apps

Nothing is set up at Expo, Apple or Google yet. For each of the two apps:

1. Check the app ID in `app.json` (`com.gatepass360.employee` and `com.gatepass360.security`).
   It cannot change after the first release.
2. Run `eas init` in the folder of the app. It writes the project ID into `app.json`, which push
   messages need.
3. Set `EXPO_PUBLIC_API_ORIGIN` in the EAS environments `development`, `preview` and
   `production` to the public address of each API. It is built into the app, so it is no place for
   secrets. A release build without it stops at the start.
4. Build with `eas build --profile preview` for testers and `--profile production` for the stores.

Push messages for the employee app:

- Give EAS a key for Apple's push service and one for Firebase. Add `google-services.json` for
  Android.
- Set `GATEPASS_PUSH_PROVIDER=expo` for the worker. Turn on enhanced push security at Expo, and set
  `GATEPASS_EXPO_ACCESS_TOKEN` to an access token, so that nobody else can send messages.

Phones at the gate: set a screen lock on each, have a supervisor approve it, and tell guards to
sign out at the end of a shift.

Every build needs a higher `version` in `app.json`. `GATEPASS_MINIMUM_APPS=employee_mobile/1.2.0,security_mobile/1.4.0` turns
older ones away. Keep the source maps that EAS makes: with them, `npx metro-symbolicate` turns the places in a failure
report into lines of our code.

## Messages

- Administrators see failed messages under Setup, Messages. Look there after changing a provider.
- SMS needs a provider and, in India, a registered sender and registered texts (DLT). A text that an
  organization changes has to be registered again before it is used.
- WhatsApp needs a business account, the consent of each recipient and approved templates. Until
  then the channel is off.
- Emergency alerts go to many people at once. Check the limits of the email and SMS providers, and
  try an alert at every location after the setup and in each drill.

## Settings that matter

All settings are listed in [.env.example](../../.env.example). For production:

- `GATEPASS_ENV=production`. It turns on secure cookies and refuses the keys of `.env.example`, the demo tenant and
  the development SMS mailbox.
- Generate every key with `openssl rand -base64 32` and keep them in a secret manager.
  Back them up apart from the database: without them, encrypted values are lost.
- To rotate a key, put the new one first and keep the old one until nothing uses it: 10
  minutes for `GATEPASS_JWT_KEYS`. Nothing re-encrypts stored values yet, so keep old
  `GATEPASS_ENCRYPTION_KEYS`.
- `GATEPASS_VISITOR_WEB_URL` and `GATEPASS_ADMIN_WEB_URL` are the public addresses of those
  apps. Links in messages start with them, and so do the codes on passes: the API and the worker
  need the same value, and changing it breaks codes that are already printed or sent.
- Never change `GATEPASS_LOOKUP_KEY`: visitors would no longer be found by their number, and
  links in new messages would not open earlier bookings and passes. Keep it apart from database
  backups: with both, somebody could compute the codes of passes.
- `GATEPASS_CLAMAV_ADDRESS` is required. The worker does not start without it.
- `GATEPASS_TRUSTED_PROXIES` must list the web apps and load balancer, and nothing wider.
  Otherwise rate limits see one address for everybody, or an address that callers invent.
- `GATEPASS_METRICS_LISTEN` must not be reachable from the internet ([monitoring.md](monitoring.md)).
- Serve everything over HTTPS. `/healthz` says the process runs, `/readyz` that it
  reaches the database.
