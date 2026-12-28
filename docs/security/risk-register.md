# Security risk register

Likelihood and impact are for the product as designed. "Open" means the control
belongs to a later phase and the risk is not yet mitigated.

| ID | Risk | L | I | Control | Status |
| --- | --- | --- | --- | --- | --- |
| R1 | Cross-tenant data leak | M | Critical | Tenant filter, RLS, composite keys, isolation tests | Phase 1 |
| R2 | Two gates admit the same pass at once | M | High | One conditional update spends a pass, and unique indexes back it up. Tested in parallel | Phases 1, 5 and 6 |
| R3 | Copied QR code used by someone else | H | High | Photo check by the operator, single entry, short validity, revocation | Phases 5 and 6. Residual: relies on the operator |
| R4 | Identity document exposed | M | Critical | Private bucket, links that end after a minute, audited access, deletion after 90 days | Phase 3. Residual: people who may open a document can copy it |
| R5 | Malicious upload | M | High | Quarantine, signature check, malware scan, scanned bytes only | Phase 3. Residual: unknown malware and PDFs with a password |
| R6 | Stolen refresh token | M | High | Rotation, reuse detection, secure storage | Phase 1 |
| R7 | OTP guessing or SMS cost abuse | H | Medium | Attempt limit per challenge, limits per contact, IP and tenant | Phase 1. CAPTCHA still to decide |
| R8 | Privilege escalation through role management | M | Critical | No granting beyond own permissions or scope | Phase 1 |
| R9 | Lost or compromised security phone | M | High | Revoking the device ends its sessions at once. The app locks after a pause, and a session ends after 4 hours without use | Phases 1 and 7. Residual: guards who share the code of a phone can work under the name of a colleague who did not sign out |
| R10 | Employee directory scraped from the public booking page | H | Medium | Three letters at least, ten results, name, designation and department only, 120 searches per address in 10 minutes. Each person can be left out | Phase 2. Residual: a patient or distributed attacker can still collect names |
| R11 | Loss of encryption keys makes contacts unreadable | L | Critical | Key IDs allow rotation. `install.sh` and the [backup procedure](../operations/backup-recovery.md) ask for a copy of the keys apart from the data | Phase 9. Residual: somebody has to do it |
| R12 | SMS sender registration in India delays launch | H | Medium | Start DLT registration early | Open, product owner |
| R13 | Evacuation register unavailable in an outage | L | Critical | It shows its age, stays on the screen without a connection, and prints. Print it regularly, or keep it open on a second device | Phases 6 and 8. The [procedure](../operations/emergency.md) is written. Residual: each site has to practise it |
| R14 | Personal data kept too long | M | High | Documents and visitor details are deleted on time, and by hand on request. A failed run raises an alert | Phase 9. Open: periods for bookings, entries and the audit log need the legal review |
| R15 | Malware scanner down, so documents cannot be reviewed | M | Medium | Files wait and are tried again for about half a day. Reception can look at the original | Phases 3 and 9, with an alert |
| R16 | Link to a booking forwarded or found | M | Medium | It can move, cancel or add a document, and shows no contacts or files. After approval it opens the passes. Moving needs a new approval | Phase 4. Residual: somebody with the link can cancel the visit or use a pass. Reception can replace a pass |
| R17 | Hosts flooded with false requests | M | Medium | Verified contact for every request, 30 requests an hour per address, online booking can be turned off | Phase 4. CAPTCHA still to decide |
| R18 | Key for links and passes leaks together with a database copy | L | High | Key in a secret manager, apart from the database and its backups | Phase 9. Backups do not hold the keys. If both leak: [incidents](../operations/incident-response.md) |
| R19 | Companions known only by name are not matched to the restriction list | M | High | Reception checks every person's document before the pass opens a gate | Phase 6. Residual: relies on reception. Asking for a contact of every companion is to decide |
| R20 | Somebody left without a scan and is listed as inside | H | Medium | Late visitors are marked. A supervisor records the exit with a reason | Phase 6. The host and the supervisors are told since Phase 8 |
| R21 | Personal data in push messages, which pass through other companies and show on locked screens | M | Medium | They name nobody and carry only the ID of the visit | Phase 7 |
| R22 | An old app version with a known fault stays in use | M | High | `GATEPASS_MINIMUM_APPS` turns old versions away. The server checks everything again, so an old app gains no access | Phase 9 |
| R23 | Somebody relies on emergency alerts alone, and a network or provider fails | H | Medium | Separate loops for alerts, several channels, failures visible in the log. The form says what an alert does not do | Phase 8. Residual: sirens, drills and the printed register stay necessary |
| R24 | A false or mistaken emergency alert | M | Low | Own permission, audit entry with name, and an all-clear message | Phase 8 |
| R25 | Somebody takes out the visitor register in bulk | H | Medium | Own permission, limits on days, rows and files, no contacts in reports, audit entry | Phase 8. Residual: a person with the permission can combine files |
| R26 | A stolen administrator account takes out all records at once | M | High | Two-step sign-in, own permission, three copies a day, other administrators are told, links end after a minute, no documents in the file | Phase 8. Residual: a file that was downloaded is out of reach |
| R27 | A dedicated server is lost together with its data or its secrets | M | High | The installer refuses to replace lost secrets, and says to copy them. Encrypted backups to another place, an alert when they are old, and a tested restore | Phase 9. Residual: backups are off until the customer names a place; the installer warns |
| R28 | Backups give an intruder all data | L | Critical | Encrypted on the server. The password is in `secrets.env`, not next to the backup | Phase 9. Residual: an intruder on the server has the password |
| R29 | A fault becomes known in something we use | H | High | CI looks in each run, which is started by hand | Phase 9. Residual: third-party images are updated by hand |
