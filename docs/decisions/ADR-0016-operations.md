# ADR-0016: Measurements, backups and old apps

Status: accepted.

## Measurements

The API and the worker offer numbers for Prometheus on an address of their own, never on the public one. Labels are routes,
codes and types, with a small, fixed number of values. **No label names a tenant or a person**: measurements are
kept longer than records, and seen by people who may not see visitors. Whoever needs to know which tenant is
affected looks in the log or the database.

The blueprint asks for OpenTelemetry-compatible observability. Its collector reads this format, so nothing has to change if
a provider wants it. Traces are left out until there is a third program.

Alerts have tests (`promtool`), as a rule that never fires looks the same as a healthy system.

## Backups of dedicated servers

A container makes a `pg_dump` and hands it to restic, then the files. The database goes first: a file that
came later is only extra, while a record without its file would be a loss.

- **Not** continuous archiving. It would lose minutes instead of hours, but needs a base backup, an archive and
  somebody who understands both. One command has to be enough for the customer's IT. The shared service gets
  continuous backup from its database provider.
- Encrypted on the server, so the place may belong to anybody.
- A login of its own that reads everything and changes nothing.
- The keys of GatePass are not in the backup. Together they would open everything.

CI deletes the example installation with all data on each push and restores it.

## Outdated apps

Each app sends its name and version. The API answers `426 APP_OUTDATED` below the minimum, and the app then asks for the
update and keeps its session. It is a setting of the server and not a table: it changes with a release, in the hands of
operations. It protects people with an old app, not the server, which trusts no app anyway.

## Failures of the apps

The apps report to our own API and to no other company. A report has the kind of error and the places in the code, and
**no message**, since messages quote data. The server refuses anything that does not look like a place in the code. One that
closes the app is kept and sent at the next start. Failures of native code are collected by the stores.
