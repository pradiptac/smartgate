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
- [ ] Screens for custom roles, devices and the audit log. The API exists; screens are Prompt 9

## Phase 2: organization and employees (Prompt 4)

- [x] Companies, locations, buildings, floors and departments: add, change, deactivate
- [x] Employees: add, change, search, assign to departments and locations
- [x] Invitations, suspension, deactivation, role assignment
- [x] Import from a CSV file, with a check and an error report before anything is saved
- [x] Search for the person to meet, without contact details
- [x] The database refuses an approval by an inactive employee
- [x] Administration screens for all of the above

Left out on purpose:

- Gates and reception desks have tables but no screens. They come with Phases 5 and 6.
- Import only adds people. It never changes someone who is already there.
- An account made without an employee record, such as the first administrator, cannot be
  linked to one later.
- The employee limit of a subscription plan comes with billing (Phase 8).

## Phase 3: visitors and documents (Prompt 5)

- [x] Visitor register: add, change, search. Contacts are encrypted and masked in lists
- [x] Rule for visitors without a mobile number or email address
- [x] Contact verification at the desk, with the same code as online
- [x] Suggestions for visitors who may already be registered. Nothing is merged
- [x] Photograph from the camera or a file
- [x] Private file storage with links that end after a minute
- [x] Upload, quarantine, type and signature check, malware scan with ClamAV
- [x] Review: verify, or reject with a reason. Versions and their history
- [x] Every opened document in the audit log
- [x] Deletion of documents at the end of their retention period
- [x] Reception screens for all of the above
- [x] API for uploads by a visitor with a verified contact

Left out on purpose:

- The upload page for visitors. It belongs to the booking form (Phase 4).
- Merging two records of the same person. Nothing in the plan asks for it.
- Deleting visitor records. Their date is recorded; the job comes with Phase 9.

## Later phases

- [ ] Phase 4: booking and approval (Prompt 6).
  - A request for somebody who has since become inactive must go to the fallback queue
  - Take a visitor's uploads into their record, or they are deleted after a day
  - A document must not be deleted before the visit it was uploaded for
  - A receptionist must reach visitors who have a booking at their location, wherever they
    were registered
  - Identity is reviewed for each booking: an older review does not count
- [ ] Phase 5: passes and QR (Prompt 7). Decide what happens to passes for a location that is
      deactivated
- [ ] Phase 6: reception and gates (Prompt 8), with the emergency register
- [ ] Phase 7: full portals and apps (Prompts 9 to 12)
- [ ] Phase 8: reports, billing
- [ ] Phase 9: hardening and deployment. Write `docs/operations/backup-recovery.md` and
      `monitoring.md`

`requirements.md`, `personas.md` and `workflows.md` are not written: blueprint sections 2,
3, 6 and 7 are the current source, and a second copy would drift.
