# Monitoring

The API and the worker offer measurements for Prometheus on the address in `GATEPASS_METRICS_LISTEN`.
Nobody outside may reach it. No label names a tenant, a person or a path with an ID. `deploy/monitoring` has
the alerts, tests for them, and a dashboard for Grafana. A dedicated server runs all of it if
`GATEPASS_ALERTS_TO` is set.

To see the dashboard of a dedicated server, open a tunnel. The password is in `secrets.env`:

```sh
ssh -L 3030:127.0.0.1:3030 server    # then http://localhost:3030, user admin
```

**A server cannot report its own death.** Let something outside open `https://<visitor app>/<organization>`
every minute and call somebody when it fails.

## What to do

| Alert | Means | Do |
| --- | --- | --- |
| ProgramDown | API, worker, backup or server measurements do not answer | `docker compose -p gatepass-dedicated ps` and `logs`. Gates: use the paper forms ([emergency.md](emergency.md)) |
| RequestsFail | More than 2% of requests end with an error of ours | Look for `"level":"ERROR"` in the log of the API. After a release: go back |
| RequestsSlow, GateSlow | One request in twenty is over 1 s; at gates over 0.5 s | Dashboard: which route, processor, connections |
| DatabaseConnectionsUsedUp | Requests wait for the database | Look for long queries in `pg_stat_activity`. Raise `pool_max_conns` in the database address |
| RateLimiterAlone | Redis is down | Start it. Limits stay in force meanwhile, for each process |
| UnknownCodesAtGates | Many codes that are no pass of ours | Gate history: who scans, where. A wrong sort of code, or somebody tries |
| ManyRefusedAtGates | Over 40% of scans are refused | Gate history, only refused ones. Often wrong opening times or time zone |
| ManyExceptionsAtGates | Many people go through without a scan | Ask the supervisor. A broken camera, or a habit |
| PasswordGuessing | Over 100 failed sign-ins in 10 minutes | Audit log: one address or many, one account or many. Block the address at the proxy. [Incident](incident-response.md) if one succeeded |
| ManyLimitedRequests | A limit refuses many requests | One address: block it. Many people behind one address: see whether the limit is right |
| AppsFail | An app reports many failures | Log of the API, `app failure`: version and places in the code. Compare with the source map of that build |
| AlertsToPeopleWait | **Emergency messages do not go out** | Tell people another way first. Then look at the worker |
| WorkWaits | Background work is over 5 minutes late | Is the worker running? Is a provider slow? |
| WorkGivenUp | A message or job failed for good | Setup, Messages shows it and can send it again |
| MessagesFail | A quarter of messages fail | The provider's status page, credit and password |
| ScannerDown | Files are not checked | `logs scanner`. It needs 2 GB of memory and a way to its updates. Files wait for half a day |
| MalwareFound | An infected file was refused | Nothing is broken. Tell the organization if it happens again |
| StorageFails | Documents and photographs do not work | `logs storage`, disk space |
| OldRecordsKept | Old visitor records were not deleted | Log of the worker, and the last rows of `data_retention_jobs` |
| BackupOld, BackupMissing, BackupUnchecked | No good backup for 13 hours, or none checked for 9 days | `logs backup`. Place full, or password changed. Then `backup.sh once` |
| DiskNearlyFull | Under 15% free | `docker system df`; `docker image prune`. Then a larger disk |
| MemoryNearlyFull | Under 7% free | What grew? The scanner needs 2 GB |
| ClockWrong | The clock is off | `timedatectl`. Passes and sign-in codes depend on it |

"page" alerts come at once and again every 4 hours, "ticket" alerts once a day.

## Logs

One JSON line for each request, with an ID that also stands in the answer and in error messages on the screen. A line has no
path, query, header or body, because those can hold tokens and names, and no address of the caller: that
is in the audit log and in the sign-ins. Docker keeps logs until they are rotated; 30 days are enough.

## Not there

- Traces across programs (OpenTelemetry). With two programs and one database, the request ID has been enough.
- Crashes of the phones' own code. App Store Connect and the Play Console collect those.
