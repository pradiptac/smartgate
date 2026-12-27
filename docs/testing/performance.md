# Performance

`make load` measures the API over HTTP, with real PostgreSQL and Redis, and the data of a large customer: 100,000
visits of 40,000 people in a year, 1,500 visitors on one day and 40 gates. It takes less than a minute. CI runs it on
every pull request and fails if 95% are not within the target.

Measured on 26 December 2026 on a cloud machine with 4 processors, shared by the API, the database on its disk, and the
test:

| What | At once | Per second | Half within | 95% within | Target for 95% |
| --- | --- | --- | --- | --- | --- |
| Ask for a code | 20 | 1844 | 9 ms | 27 ms | 300 ms |
| Enter the code | 20 | 1985 | 10 ms | 13 ms | 300 ms |
| Book a visit | 20 | 427 | 43 ms | 69 ms | 500 ms |
| Scan a code, twice a second at each gate | 40 | 80 | 7 ms | 12 ms | 300 ms |
| Scan a code, without a pause | 40 | 921 | 42 ms | 52 ms | None |
| Confirm an entry, twice a second at each gate | 40 | 80 | 9 ms | 14 ms | 300 ms |
| Confirm an entry, without a pause | 40 | 374 | 94 ms | 166 ms | None |
| See who is inside, with 1,500 people | 10 | 75 | 125 ms | 175 ms | 500 ms |
| Open the emergency register | 10 | 83 | 112 ms | 141 ms | 1 s |
| Confirm an exit, twice a second at each gate | 40 | 80 | 9 ms | 14 ms | 300 ms |
| Confirm an exit, without a pause | 40 | 496 | 76 ms | 114 ms | None |
| List today's bookings at reception | 10 | 128 | 74 ms | 91 ms | 500 ms |
| Compare the last weeks on the first page | 10 | 77 | 129 ms | 167 ms | 500 ms |
| See a report of 90 days | 4 | 6 | 660 ms | 677 ms | 3 s |
| Download 25 days as Excel | 2 | 5 | 356 ms | 413 ms | 10 s |

A real gate needs about one scan every five seconds, a tenth of the pace that has a target. "Without a pause" shows how
much a machine can do. It has no target, because it differs a lot between machines.

## The disk matters most

Every entry and exit is written to the disk before the gate gets its answer. If the disk stops for a moment, gates wait.
The last column that the test prints is the slowest of many tiny writes beside it, so a slow disk can be told from
slow code.

CI keeps the database of this test in memory. Its disk stops now and then, for up to 0.8 seconds. Of four runs of the
same code on that disk, three missed the target for entries, each time while the tiny write was slow too. Four runs in
memory all met it, with 95% of entries within 12 ms. **So CI finds slow code, and says nothing about the disk of a
server.** For that, run `make load` on the server before it is used, and watch the alert GateSlow.

Entries suffer more from a slow disk than exits do. The likely reason is that entries of one organization wait for
each other: each adds one to the count of visitors for the month, until it is on the disk. At the pace of real gates this
does not matter. If it ever does, count at the end of the day instead.

`pool_max_conns` in the database address sets how many connections a program uses; here there were four.

That one pass admits one person, however many gates scan it at once, is tested for correctness and not for
speed (`TestSimultaneousScansOpenOneVisit`, `TestOnlyOneOfManySimultaneousEntriesSucceeds`).

Not measured: many customers on one database, the network of a site, uploads and the malware scanner, message
providers, the web pages, and days of steady load. Watch the [dashboard](../operations/monitoring.md) for these.
