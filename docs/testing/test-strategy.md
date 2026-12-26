# Test strategy

| Level | Tool | Covers |
| --- | --- | --- |
| Database | Go, PostgreSQL | Isolation for every table, status rules, concurrent entry, migrations up and down |
| API | Go, PostgreSQL | Behaviour through HTTP, with every action tried in every state of a booking. Every response is checked against `openapi.yaml` |
| Files | Go, VersityGW | Links, uploads and deletion against a real storage service |
| Client packages | Vitest | Session renewal, sign-in forms, times in other time zones, colour contrast, security headers |
| Hindi | TypeScript, Vitest, Jest, Playwright | Every text of the visitor pages and the security app, every message of the server that can reach them, and screens on which no English word is left |
| Passes | Go, Playwright, jsQR | Every state of a pass, double use in parallel, printed names in twelve scripts, and the code on the screen read back by a scanner library |
| Gates | Go, Playwright | Every refusal, 20 entries and exits in parallel, entry against withdrawal, repeated requests, devices, exceptions, restrictions, and a pass read by a simulated camera |
| Mobile | Jest | Sign-in, secure storage, links and push messages, and at the gate: single scans and decisions, forgetting a code, lock, revoked phone, no connection |
| Mobile, in a browser | Playwright | Both apps against the real API, from registering a phone to an exit, with a pass read by a simulated camera |
| Every operation | Go | The whole contract without a session, without a role, and with the IDs of another organization ([review](security-review.md)) |
| Speed | Go, PostgreSQL, Redis | A year of visits and 40 guards at once ([performance](performance.md)) |
| Installation | Shell, Docker | Install, update, back up, lose everything, restore. Alerts with `promtool` |
| Known faults | govulncheck, pnpm audit, Trivy, Gitleaks | Go modules, npm packages, images, all commits |
| End to end | Playwright | Real API, worker, database, mailbox, storage, ClamAV and browser, with accessibility checks |
| Other browsers | Playwright | The same tests of the web portals in Firefox and in the engine of Safari, and the visitor pages at the size of an iPhone |

Principles:

- Test through the public interface: HTTP for the API, labels and buttons for screens.
- A missing database fails the tests. Isolation tests that quietly do not run are worse
  than none.
- Security rules and state changes are tested with requests in parallel, not only one
  after another.
- Never skip a failing test to get a green build.

Not covered yet: Amazon S3 itself, a real camera or gate scanner, a real card printer, the mobile apps on a device or simulator (camera, flashlight, screen lock, push messages, tab
bar), delivery by Expo, days of steady load, and Safari itself. Playwright runs the engine of Safari on Linux. The
pickers for dates, times and files, the camera and the keyboard of an iPhone need a real one.
