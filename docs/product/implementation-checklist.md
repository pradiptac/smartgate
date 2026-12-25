# Implementation checklist

A box is ticked only when the item has tests that pass. Phase numbers follow
blueprint section 23; prompts follow section 24.3.

Dependencies: 0 → 1 → 2 → 3 → 4 → 5 → 6. Phase 7 needs 6. Phase 8 needs 6.
Phase 13 (notifications) can run beside 4 and later.

## Phase 0: assessment (Prompt 0)

- [x] Repository assessment and plan review
- [x] ADRs, risk register, checklist, README

## Phase 1: foundation (Prompts 1 to 3)

- [x] Go backend: API, worker, migrations, tenant setup
- [x] Three web apps with shared API client, controls and theme
- [x] Two mobile apps with shared screens. Tested in Jest and bundled, **not run on a device**
- [x] Compose environment, `.env.example`, Makefile
- [x] CI on every push: lint, types, tests, generated code, end to end, image build
- [x] Schema: 73 tables, reversible migrations
- [x] Tenant isolation on every tenant table
- [x] Sign-in, refresh, sign-out, password links, two-step verification, session list
- [x] Visitor contact verification by mobile or email
- [x] Roles, scopes, assignment, suspension, audit log
- [x] Gate device registration, approval, revocation
- [x] Email delivery through the outbox
- [ ] SMS delivery. Needs a provider and DLT registration (product owner)
- [ ] Screens for users, roles, devices and the audit log. The API exists; screens are Prompt 9

## Later phases

- [ ] Phase 2: organization and employees (Prompt 4)
- [ ] Phase 3: visitors and documents (Prompt 5). Choose a local object store. Write
      `docs/security/document-security.md` and `privacy-retention.md`
- [ ] Phase 4: booking and approval (Prompt 6)
- [ ] Phase 5: passes and QR (Prompt 7)
- [ ] Phase 6: reception and gates (Prompt 8), with the emergency register
- [ ] Phase 7: full portals and apps (Prompts 9 to 12)
- [ ] Phase 8: reports, billing
- [ ] Phase 9: hardening and deployment. Write `docs/operations/backup-recovery.md` and
      `monitoring.md`

`requirements.md`, `personas.md` and `workflows.md` are not written: blueprint sections 2,
3, 6 and 7 are the current source, and a second copy would drift.
