# Security risk register

Likelihood and impact are for the product as designed. "Open" means the control
belongs to a later phase and the risk is not yet mitigated.

| ID | Risk | L | I | Control | Status |
| --- | --- | --- | --- | --- | --- |
| R1 | Cross-tenant data leak | M | Critical | Tenant filter, RLS, composite keys, isolation tests | Phase 1 |
| R2 | Two gates admit the same pass at once | M | High | Unique indexes in the schema; row locks and concurrency tests with the gate module | Schema in Phase 1, open until 6 |
| R3 | Copied QR code used by someone else | H | High | Photo check by the operator, single entry, short validity, revocation | Open, Phases 5 and 6. Residual: relies on the operator |
| R4 | Identity document exposed | M | Critical | Private bucket, short-lived URLs, audited access | Open, Phase 3 |
| R5 | Malicious upload | M | High | Quarantine, signature check, malware scan | Open, Phase 3 |
| R6 | Stolen refresh token | M | High | Rotation, reuse detection, secure storage | Phase 1 |
| R7 | OTP guessing or SMS cost abuse | H | Medium | Attempt limit per challenge, limits per contact, IP and tenant | Phase 1. CAPTCHA still to decide |
| R8 | Privilege escalation through role management | M | Critical | No granting beyond own permissions or scope | Phase 1 |
| R9 | Lost or compromised security phone | M | High | Device approval and revocation end its sessions | Phase 1 |
| R10 | Employee directory scraped from the public booking page | H | Medium | Three letters at least, ten results, name, designation and department only, 120 searches per address in 10 minutes. Each person can be left out | Phase 2. Residual: a patient or distributed attacker can still collect names |
| R11 | Loss of encryption keys makes contacts unreadable | L | Critical | Key IDs allow rotation. Backup of keys apart from data | Open, Phase 9 |
| R12 | SMS sender registration in India delays launch | H | Medium | Start DLT registration early | Open, product owner |
| R13 | Evacuation register unavailable in an outage | L | Critical | Show data age, printed fallback procedure | Open, Phase 8 |
| R14 | Personal data kept too long | M | High | Retention dates recorded, deletion jobs | Open, Phase 9. Needs legal review |
