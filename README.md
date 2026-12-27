# GatePass 360

Visitor management and digital gate passes for organizations. All phases of the
plan are built: sign-in, access control, the organization and its employees, visitors with
their identity documents, booking and approving visits, visitor passes, the gate with its
emergency register, the portals, two mobile apps, notifications, reports, subscriptions, and
installation on a customer's own server with backups and monitoring. **No customer uses it yet**: read what is
[missing](docs/product/known-limitations.md) and the [checklist](docs/product/implementation-checklist.md).

## Run it

You need Docker, Go 1.27, Node 24 and pnpm 10.

```sh
make services migrate demo   # database, mailbox, file storage and a sample tenant
make api                     # in one terminal
make worker                  # in another
pnpm install && pnpm dev     # in a third
```

| Open                         | For                                                                                      |
| ---------------------------- | ---------------------------------------------------------------------------------------- |
| http://localhost:3000        | Administration. Organization `demo`, `hr@demo.example`, `gatepass-demo-1`                |
| http://localhost:3000/visits | A host who answers requests. Organization `demo`, `asha@demo.example`, `gatepass-demo-1` |
| http://localhost:3001        | Reception. Organization `demo`, `reception@demo.example`, `gatepass-demo-1`              |
| http://localhost:3001/gate   | The gate. `security@demo.example`, and `supervisor@demo.example` to approve the browser  |
| http://localhost:3002/demo   | Visitors                                                                                 |
| http://localhost:8025        | Every email and text message the system sends                                            |

The administrator, `admin@demo.example`, has no password yet: open the invitation in the
mailbox. For a mobile app, copy `apps/employee-mobile/.env.example` (or that of `security-mobile`) to `.env`, enter your
computer's address, and run `pnpm --filter employee-mobile start`.

Uploaded files are checked for malware. Without a scanner, only the harmless EICAR test file
is found. For real scans, run `docker compose --profile scanner up -d --wait` and set
`GATEPASS_CLAMAV_ADDRESS=localhost:3310` in `.env`.

If you have an older `.env`, copy the new settings from `.env.example`.

## Test it

```sh
make test   # backend, packages and mobile apps
make lint
make load   # speed with a year of visits
pnpm build && pnpm e2e   # real browser; needs the services, migrations and demo tenant
pnpm e2e:safari && pnpm e2e:firefox   # the same screens in the other browsers
```

## Find your way

- [FEATURES.md](FEATURES.md): what the product does, for everybody
- [API.md](API.md): every operation of the API and its errors
- [CLAUDE.md](CLAUDE.md): the project rules

| Folder                                 | Holds                                                                                          |
| -------------------------------------- | ---------------------------------------------------------------------------------------------- |
| [backend](backend)                     | API, worker, migrations, and the API contract in `backend/api/openapi.yaml`                    |
| `apps`                                 | Three web apps and two mobile apps                                                             |
| `packages`                             | API client, shared screens and colours                                                         |
| [docs/architecture](docs/architecture) | How the parts fit together                                                                     |
| [docs/decisions](docs/decisions)       | Why it is built this way, and where it departs from the [blueprint](docs/product/blueprint.md) |
| [docs/security](docs/security)         | Threats, access rules, open risks                                                              |
| [docs/operations](docs/operations)     | Installing, backups, monitoring, incidents, releases                                           |
