# Test strategy

| Level | Tool | Covers |
| --- | --- | --- |
| Database | Go, PostgreSQL | Isolation for every table, status rules, concurrent entry, migrations up and down |
| API | Go, PostgreSQL | Behaviour through HTTP. Every response is checked against `openapi.yaml` |
| Client packages | Vitest | Session renewal, sign-in forms, colour contrast, security headers |
| Mobile | Jest | Sign-in and secure storage |
| End to end | Playwright | Real API, worker, database, mailbox and browser, with accessibility checks |

Principles:

- Test through the public interface: HTTP for the API, labels and buttons for screens.
- A missing database fails the tests. Isolation tests that quietly do not run are worse
  than none.
- Security rules and state changes are tested with requests in parallel, not only one
  after another.
- Never skip a failing test to get a green build.

Not covered yet: the mobile apps on a device or simulator, load, and browsers other than
Chromium.
