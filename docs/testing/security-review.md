# Security review

Done with Phase 9, on 26 December 2026, by the team that built GatePass, with tests and tools. It is **no replacement
for an external penetration test**, which has to come before the first customer. It claims no compliance with
any standard; the topics follow OWASP ASVS and the OWASP API Security Top 10.

| Area | Tried | Result | Evidence |
| --- | --- | --- | --- |
| Tenant isolation | Every operation of the API with 32 kinds of IDs of another organization, by somebody who may do everything in their own | Nothing found, shown or changed | `sweep_test.go` |
| RLS | Reads and writes in every table with the login of the API; logins that bypass it | Refused. The API does not start with such a login | `isolation_test.go` |
| RBAC | Every operation without a session, and without a role | Refused, except a person's own data | `sweep_test.go`, `access_test.go` |
| Authentication | Guessing, forged and altered tokens, reused codes, other organizations | Refused, limited and locked | `auth_test.go` |
| Session revocation | Suspension, changed roles, lost device, reused refresh token | Ends at once | `auth_test.go`, `access_test.go` |
| OTP abuse | Guessing in parallel, reuse, flooding a number or address | 5 tries, one use, limits per contact, address and organization | `visitor_test.go` |
| QR replay | Used, replaced, withdrawn, expired passes, and other places | Refused | `pass_test.go`, `gate_test.go` |
| Simultaneous entry and exit | 20 scans at once, entry against withdrawal | One entry, one exit | `gate_test.go`, `rules_test.go` |
| Object storage | Without a link, with an old one, another file or type | Refused | `storage_test.go`, `document_test.go`, `deploy/dedicated/test.sh` |
| Malware upload | Test virus, disguised files, swapped after the check, scanner off | Never shown to staff unchecked without a warning | `document_test.go`, end-to-end test with ClamAV |
| Rate limits | Each limit, with and without Redis, invented addresses | In force | `ratelimit_test.go`, `middleware_test.go` |
| Audit log | Change and delete, also as owner of the table | Refused by the database | `rules_test.go` |
| Backup and restore | Everything deleted, then restored for every pull request | Complete, and unreadable without the password | `deploy/dedicated/test.sh` |
| Notification retries | Failing provider, crashed worker, expired codes | Tried 8 times, never sent after its time | `outbox_test.go`, `message_test.go` |
| Mobile storage | What stays on a phone after sign-in, scan and sign-out | Only the session, in the keychain | `app.test.tsx` of both apps |
| PWA cache | What stays in a browser after a visit was opened | One page without data | `visitor.spec.ts` |
| Dependencies | `govulncheck`, `pnpm audit`, Trivy for three images | None known in what we ship | CI, every pull request and week |
| Secrets in the source | Gitleaks over all commits | Only the development keys | CI |

## Found and repaired

| Found | Repair |
| --- | --- |
| The development keys in `.env.example` were accepted in production. Whoever copied the file would have had keys that everybody can read | Refused outside development |
| The web images carried npm, with known faults, although nothing uses it | Removed |
| Notifications kept names of visitors for ever | Deleted with the visitor, and after 90 days |
| Visitor records were never deleted | Deleted after the retention period |
| No way to turn away an app with a hole | `GATEPASS_MINIMUM_APPS` |

## Left open

- Some moderate faults and one high in tools for building and testing (`glob`, `minimatch`, `parse5`), which
  see only our own files. Their makers have to move to the repaired versions. CI fails for high ones in what we ship.
- The third-party images for PostgreSQL, storage, scanner, proxy and monitoring are not checked in CI. Update
  them with each release.
- What the [threat model](../security/threat-model.md) lists under known limits.

For the external test, hand over this page, the threat model, the API contract, and accounts for every role in
two organizations on staging.
