# Deployment

The backend image is built and starts, and the development setup has been run from an
empty database. **No production environment exists yet**; Phase 9 covers hosting, backup
and monitoring.

## Database logins

Migrations create three group roles without passwords. Create one login for each program:

```sql
CREATE ROLE gatepass_api LOGIN PASSWORD '...' IN ROLE gatepass_app;
CREATE ROLE gatepass_jobs LOGIN PASSWORD '...' IN ROLE gatepass_worker;
CREATE ROLE gatepass_ops LOGIN PASSWORD '...' IN ROLE gatepass_platform;
```

The login that runs migrations owns the tables and is exempt from tenant isolation. The
API and worker refuse to start with it.

## Order

1. Run `/migrate up` as a one-off job. Two at once are safe: one waits.
2. Start `/api` and `/worker` from the same image.
3. Start the web apps with `GATEPASS_API_ORIGIN` set to the API's internal address.
4. Create a customer: `/provision tenant -slug acme -name "Acme" -admin-name "..." -admin-email "..."`.

## Settings that matter

All settings are listed in [.env.example](../../.env.example). For production:

- `GATEPASS_ENV=production`. It turns on secure cookies and refuses the demo tenant and
  the development SMS mailbox.
- Generate every key with `openssl rand -base64 32` and keep them in a secret manager.
  Back them up apart from the database: without them, encrypted values are lost.
- To rotate a key, put the new one first and keep the old one until nothing uses it: 10
  minutes for `GATEPASS_JWT_KEYS`. Nothing re-encrypts stored values yet, so keep old
  `GATEPASS_ENCRYPTION_KEYS`.
- `GATEPASS_TRUSTED_PROXIES` must list the web apps and load balancer, and nothing wider.
  Otherwise rate limits see one address for everybody, or an address that callers invent.
- Serve everything over HTTPS. `/healthz` says the process runs, `/readyz` that it
  reaches the database.
