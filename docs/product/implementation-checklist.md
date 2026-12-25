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

## Phase 4: booking and approval (Prompt 6)

- [x] Public booking: location, person to meet, time, purpose, people who come along
- [x] Verified mobile number or email address, used for one booking
- [x] Identity document with the booking or later. Types of visit can do without
- [x] Privacy notice of the organization, accepted before anything is sent
- [x] Approve or decline with a comment, by the person to meet only
- [x] Administrators answer, with a reason, when the person to meet cannot
- [x] Cancel and move, by the visitor, the host and reception
- [x] A page where the visitor follows the visit, without an account
- [x] Invitations by employees, and visits booked at the desk
- [x] Messages by email or text through the outbox, with a reminder before the visit
- [x] Requests expire, and visits where nobody came are closed
- [x] Every action tried in every state, and decisions tried in parallel
- [x] Screens for visitors, hosts, reception and the booking rules

Left out on purpose:

- A screen for types of visit. The API reads them; until there is a screen they are added
  in the database.
- Checking the restriction list. It comes with its own screens in Phase 6.
- Pushing requests to a phone. Hosts get an email until the employee app is built (Phase 7).

## Phase 5: passes and QR (Prompt 7)

- [x] A pass for each person as soon as a visit is approved
- [x] 256-bit tokens, of which only the hash is stored ([how](../decisions/ADR-0009-visitor-passes.md))
- [x] Codes without any personal data, read back by a scanner library in the end-to-end test
- [x] Validity with a margin before and after the visit, set by the organization
- [x] Withdraw and replace a pass. The old code stops working at once
- [x] Cancelling or moving a visit withdraws its passes, enforced by the database
- [x] A location with visits to come cannot be deactivated
- [x] Replay, expiry, withdrawal and double use, also in parallel
- [x] Pass page for the visitor, and the pass as a PDF file
- [x] Visitor card for reception to print, only after the identity check
- [x] Card designs for each organization, with versions
- [x] Links to passes in messages, and a message when a pass is replaced or withdrawn
- [x] History of each pass, and a list to find a pass by its number

Left out on purpose:

- A logo on passes. It needs an upload and its checks; the organization's name and colour are
  there.
- Another design for each type of visit. Types of visit have no screen yet.

## Phase 6: reception and gates (Prompt 8)

- [x] Scan and decision are separate: a scan alone lets nobody in ([how](../decisions/ADR-0010-gates.md))
- [x] Photo, host, purpose and times are shown before the decision
- [x] Entry and exit in one transaction each, tried 20 times in parallel
- [x] A repeated confirmation counts once
- [x] Each kind of refusal has its own message, and is recorded
- [x] Permission, assigned gate and approved device are checked for every scan
- [x] Browsers as gate devices, approved and revoked by a supervisor
- [x] Code reader and camera. The end-to-end test reads a pass with a simulated camera
- [x] Entry and exit without a scan, with a permission and a reason. No other check is skipped
- [x] People who come without a booking: registered, approved by the host and let in
- [x] A visit cannot be cancelled or moved once somebody is inside, enforced by the database
- [x] Leaving completes the visit
- [x] Restriction list, checked when booking, approving, issuing passes and at the gate
- [x] Putting somebody on the list withdraws their passes
- [x] Today's visitors and who is inside, for reception
- [x] Emergency register that prints and says how old it is
- [x] Search visits by contact and pass number
- [x] Activity at the gates, and audit entries

Left out on purpose:

- Telling the host that a visitor has arrived, and warnings about visitors who stay too long.
  They come with notifications (Prompt 13). Late visitors are marked on the lists.
- Different rules for each gate, and supervisors signing off exceptions. The tables exist.
- A warning when one code is scanned at two gates at once. Only one gets in, and the other scan is
  in the activity list.
- Working without a connection. A gate that cannot reach the server lets nobody in through
  GatePass.

## Later phases

- [ ] Phase 7: full portals and apps (Prompts 9 to 12)
- [ ] Phase 8: reports, billing
- [ ] Phase 9: hardening and deployment. Write `docs/operations/backup-recovery.md` and
      `monitoring.md`

`requirements.md`, `personas.md` and `workflows.md` are not written: blueprint sections 2,
3, 6 and 7 are the current source, and a second copy would drift.
