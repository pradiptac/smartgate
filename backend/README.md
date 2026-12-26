# Backend

A Go modular monolith: `cmd/api` serves REST, `cmd/worker` sends messages
checks uploaded files and prepares copies of all records, `cmd/migrate` changes the schema, `cmd/provision` creates
tenants, plans, subscriptions and the storage bucket. The reasons
are in [docs/decisions](../docs/decisions).

| Folder | Holds |
| --- | --- |
| `api/openapi.yaml` | The API contract. Tests check every response against it. |
| `migrations/` | The schema, applied in order. Never edit one that has been released. |
| `queries/` | SQL that sqlc turns into `internal/database/db`. |
| `internal/paper` | Draws PDF and SVG pages. Its fonts, Archivo and Noto, are under the SIL Open Font License, in `fonts/OFL.txt`. |
| `internal/<feature>` | One package per feature: rules, HTTP handlers, tests. |

## Rules that tests enforce

- Every tenant table has row-level security, and tenant data is reached only through
  `database.DB.InTenant`. A new table needs `CALL app.protect_tenant_table('name')` and a
  row in `internal/database/testdata/seed_tenant.sql`.
- Every route is in `openapi.yaml`, and every permission is both in `internal/rbac` and
  in a migration.

## Tests

Tests need PostgreSQL 16, Redis and S3-compatible storage. `docker compose up -d --wait`
in the repository root provides them. Other servers can be named with
`GATEPASS_TEST_DATABASE_URL` (a superuser), `GATEPASS_TEST_REDIS_ADDRESS` and
`GATEPASS_TEST_STORAGE_ENDPOINT`. The bucket `gatepass-test` is made for the tests.

```sh
go test ./...          # everything
go test -short ./...   # only what needs no database
```

Each test gets its own database, copied from a migrated template and dropped afterwards.
