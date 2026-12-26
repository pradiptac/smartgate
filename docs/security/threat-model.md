# Threat model

Covers what is built: sign-in, access control, visitor contact verification, messages and
tenant isolation, organization and employee management,
visitors and their documents ([details](document-security.md)), booking and approval, visitor
passes, gates, and the mobile apps. Open risks are in
the [risk register](risk-register.md).

| Attacker | Tries to | Stopped by | Test |
| --- | --- | --- | --- |
| Customer of another tenant | Read or change data by guessing IDs | Tenant from the session, RLS, composite keys. The answer is "not found" | `isolation_test.go`, `access_test.go` |
| Anyone | Find out who has an account | Same answer and similar work for every failed sign-in | `auth_test.go` |
| Anyone | Guess passwords or codes | Argon2id, account lock, limits per address and account, a used code is refused | `auth_test.go`, `visitor_test.go` |
| Anyone | Run up SMS costs | Limits per contact, address and tenant | `visitor_test.go` |
| Anyone | Sign in with a forged or stolen answer of Microsoft or Google | Signature, audience, issuer, directory, end and nonce are checked; PKCE; a sealed cookie ties the end to the browser that began | `company_sign_in_test.go` |
| Guest in a customer's directory | Come in under an address they chose | Guests are refused, and Google needs an address that it verified in the domain | `company_sign_in_test.go` |
| New employee | Come in as the person who had their address before | After the first time the account counts and not the address | `company_sign_in_test.go` |
| Token thief | Keep a stolen session alive | 10-minute access tokens, rotation, reuse ends the session | `auth_test.go` |
| Malicious website | Act through a signed-in browser | `SameSite=Strict`, required header, no CORS, no framing | `auth_test.go`, `proxy.test.ts` |
| Script injected into a page | Steal the session | Script nonce, refresh token out of reach of scripts | `staff.spec.ts` |
| Dishonest administrator | Gain more than their role, or hide it | No granting beyond own access, append-only audit | `access_test.go`, `rules_test.go` |
| Anyone | Copy the employee directory from the visitor page | Short result lists, no contact details, limits per address | `employee_test.go` |
| HR administrator | Take over an administrator by changing their email or inviting them again | Same rule as for roles: no reach beyond own access | `employee_test.go` |
| Visitor | Upload malware or a disguised file for reception to open | Quarantine, first bytes, scan, forced type | `document_test.go`, `reception.spec.ts` |
| Visitor | Swap a file after its check | Checksum, and a final key without upload link | `document_test.go` |
| Anyone with an old link | See an identity document | Links end after a minute and are not cached | `document_test.go`, `storage_test.go` |
| Curious employee | Look through identity documents | Permission and location scope, every look recorded | `document_test.go` |
| Employee or receptionist | Approve a visit to somebody else | Only the person to meet answers, checked in the API and by the database. An override needs a permission and a reason | `booking_test.go` |
| Two people | Give two answers to one request at once | The booking is locked while it is decided. An answer names the request it is about | `booking_test.go` |
| Visitor | Get a time approved, then change it | A move asks the host again | `booking_test.go`, `visitor.spec.ts` |
| Anyone | Guess the link to a booking | 256-bit token, only its hash is stored, limits per address, the same answer for every wrong link | `booking_test.go` |
| Anyone | Guess or alter the code of a pass | 256-bit token, limits per address, the same answer for every wrong code | `pass_test.go` |
| Somebody with a picture of an old code | Come in with it | Replaced, withdrawn, expired and used passes are refused. The database allows one working pass per person | `pass_test.go`, `rules_test.go`, `passes.spec.ts` |
| Two people with the same code | Come in at the same moment | Spending a pass is one conditional update, tried 20 times in parallel | `pass_test.go` |
| Two gates | Let in one pass at the same moment | The booking is locked, unique indexes behind it, 20 scans in parallel | `gate_test.go` |
| Guard | Scan at home, at another gate or on a private phone | Role for the gate, and a device approved for it. Both are read again for each scan | `gate_test.go` |
| Thief of a gate device | Go on scanning | Revoking ends its sessions at once | `gate_test.go`, `gate.spec.ts` |
| Somebody who picks up the phone of a guard | Work in the guard's name | The app locks after a minute away or ten without use, and after a restart | `security-mobile/src/app.test.tsx` |
| Finder of a phone | Find codes of passes on it | A scanned code is in memory only, for two minutes at most | `security-mobile/src/app.test.tsx` |
| Onlooker, or a company that delivers push messages | Learn who visits whom | A push names nobody | `notification_test.go`, `push_test.go` |
| Next person who signs in on a phone | Get the messages of the one before | A push token belongs to one session | `notification_test.go` |
| Finder of a visitor's phone | Read a visit from the storage of the browser | The service worker keeps one page without data | `visitor.spec.ts` |
| Supervisor | Let in somebody who should be refused, as an exception | An exception replaces only the scan. Reason and name are kept | `gate_test.go` |
| Blocked visitor | Book again, or use a pass they have | Checked when booking, approving, issuing and at the gate. The database refuses the entry | `gate_test.go`, `rules_test.go` |
| Guard | Try codes until one works | 300 scans in 5 minutes for each person, 256-bit tokens, every refusal recorded | `gate_test.go` |
| Finder of a pass | Learn about the visitor | No contacts, photograph or document. After the visit, no name either | `pass_test.go` |
| Visitor without an identity check | Get a visitor card | Printing is refused until reception has checked the document | `pass_test.go` |
| Visitor | Enter a name that a spreadsheet runs as a formula | An apostrophe in CSV, text cells in Excel | `report/file_test.go` |
| Administrator | Turn a message with a code into a trap | Texts with codes and password links cannot be changed | `message_test.go` |
| Thief of a backup | Read it | Encrypted before it leaves the server; the keys are kept elsewhere | `deploy/dedicated/test.sh` |
| Whoever reads measurements or failure reports | Learn about visitors | No names, IDs, messages or organizations in them | `metrics_test.go`, `mobileapp_test.go` |
| Holder of a database copy | Use tokens or codes from it | Hashes only; pending messages are encrypted | `auth_test.go`, `visitor_test.go` |

## Known limits

- Whoever has the code of a pass can use it until somebody else does. The operator has to
  compare the person with the photograph. GatePass shows it and cannot check that they did.
- A visitor without a photograph can be let in. The screen says that there is none.
- Somebody with a database copy and `GATEPASS_LOOKUP_KEY` can compute links and codes.
- A blocked visitor can come back with another number and address, or as somebody's companion
  under any name. Reception sees visitors with the same name.
- The lock of the security app trusts the lock of the phone. Guards who share its code can open each
  other's session, so they have to sign out at the end of a shift.
- The security app does not stop screenshots.
- Verification codes are limited to 30 an hour from one address. A busy reception desk that
  verifies every visitor shares that limit with the visitors on its network.
- An attacker inside the 10-second grace period can use a stolen refresh token once
  without being noticed.
- An administrator of a customer who sets up a directory of their own can sign in as others there,
  except where two-step sign-in is set up. It is in the audit log.
- Failing on purpose can lock somebody out for 15 minutes.
- There is no CAPTCHA, so a distributed attacker can reach the per-tenant SMS limit.
- The system administrator who holds the database owner login can bypass isolation. Keep
  that login for migrations.
- No outside penetration test has been done. Our own is in the [security review](../testing/security-review.md).
