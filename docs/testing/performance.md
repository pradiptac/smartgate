# Performance

`make load` measures the API over HTTP, with real PostgreSQL and Redis, and the data of a large customer: 100,000
visits of 40,000 people in a year, 1,500 visitors on one day and 40 gates. It takes less than a minute. CI runs it on
every push and fails if 95% are not within the target.

Measured on 26 December 2026 on a cloud machine with 4 processors, shared by the API, the database and the test:

| What | At once | Per second | Half within | 95% within | Target for 95% |
| --- | --- | --- | --- | --- | --- |
| Ask for a code | 20 | 1974 | 9 ms | 28 ms | 300 ms |
| Enter the code | 20 | 2220 | 9 ms | 11 ms | 300 ms |
| Book a visit | 20 | 433 | 43 ms | 61 ms | 500 ms |
| Scan a code, twice a second at each gate | 40 | 80 | 6 ms | 9 ms | 300 ms |
| Scan a code, without a pause | 40 | 826 | 45 ms | 62 ms | None |
| Confirm an entry, twice a second at each gate | 40 | 80 | 9 ms | 12 ms | 300 ms |
| Confirm an entry, without a pause | 40 | 437 | 87 ms | 106 ms | None |
| See who is inside, with 1,500 people | 10 | 79 | 113 ms | 185 ms | 500 ms |
| Open the emergency register | 10 | 82 | 110 ms | 151 ms | 1 s |
| Confirm an exit, twice a second at each gate | 40 | 80 | 9 ms | 12 ms | 300 ms |
| Confirm an exit, without a pause | 40 | 520 | 76 ms | 87 ms | None |
| List today's bookings at reception | 10 | 137 | 69 ms | 86 ms | 500 ms |
| See a report of 90 days | 4 | 6 | 595 ms | 839 ms | 3 s |
| Download 30 days as Excel | 2 | 4 | 396 ms | 426 ms | 10 s |

A real gate needs about one scan every five seconds, a tenth of the pace that has a target. "Without a pause" shows how
much a machine can do. It has no target, because it differs a lot between machines: CI has measured between 164 and 419
entries a second with the same code. Entries of one organization wait for each other for a moment, as each adds one to
its count of visitors for the month.

`pool_max_conns` in the database address sets how many connections a program uses; here there were four.

That one pass admits one person, however many gates scan it at once, is tested for correctness and not for
speed (`TestSimultaneousScansOpenOneVisit`, `TestOnlyOneOfManySimultaneousEntriesSucceeds`).

Not measured: many customers on one database, the network of a site, uploads and the malware scanner, message
providers, the web pages, and days of steady load. Watch the [dashboard](../operations/monitoring.md) for these.
