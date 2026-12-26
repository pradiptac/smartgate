# Performance

`make load` measures the API over HTTP, with real PostgreSQL and Redis, and the data of a large customer: 100,000
visits of 40,000 people in a year, 1,500 visitors on one day and 40 guards scanning without a pause. It takes
half a minute. CI runs it on every push and fails if 95% are not within the target.

Measured in CI on 26 December 2026: 4 processors shared by the API, the database and the test itself.

| What | At once | Per second | Half within | 95% within | Target for 95% |
| --- | --- | --- | --- | --- | --- |
| Ask for a code | 20 | 1773 | 10 ms | 19 ms | 300 ms |
| Enter the code | 20 | 1902 | 10 ms | 12 ms | 300 ms |
| Book a visit | 20 | 396 | 47 ms | 68 ms | 500 ms |
| Scan a code at a gate | 40 | 675 | 53 ms | 67 ms | 300 ms |
| Confirm an entry | 40 | 419 | 93 ms | 105 ms | 300 ms |
| See who is inside, with 1,500 people | 10 | 78 | 113 ms | 185 ms | 500 ms |
| Open the emergency register | 10 | 86 | 109 ms | 135 ms | 1 s |
| Confirm an exit | 40 | 476 | 83 ms | 94 ms | 300 ms |
| List today's bookings at reception | 10 | 121 | 77 ms | 100 ms | 500 ms |
| See a report of 90 days | 4 | 6 | 613 ms | 637 ms | 3 s |
| Download 30 days as Excel | 2 | 6 | 339 ms | 392 ms | 10 s |

A gate needs about one scan every five seconds, so one small server has room for far more gates than any customer has.
The times are high mainly because 40 callers share four database connections; one caller alone waits a few
milliseconds. `pool_max_conns` in the database address changes the number.

That one pass admits one person, however many gates scan it at once, is tested for correctness and not for
speed (`TestSimultaneousScansOpenOneVisit`, `TestOnlyOneOfManySimultaneousEntriesSucceeds`).

Not measured: many customers on one database, the network of a site, uploads and the malware scanner, message
providers, the web pages, and days of steady load. Watch the [dashboard](../operations/monitoring.md) for these.
