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
- [x] CI for every pull request into `main`, every week, and by hand: lint, types, tests, generated code, end to end, image build
- [x] Schema: 75 tables, reversible migrations
- [x] Tenant isolation on every tenant table
- [x] Sign-in, refresh, sign-out, password links, two-step verification, session list
- [x] Visitor contact verification by mobile or email
- [x] Roles, scopes, assignment, suspension, audit log
- [x] Gate device registration, approval, revocation
- [x] Email delivery through the outbox
- [ ] SMS delivery. Needs a provider and DLT registration (product owner)
- [x] Screens for custom roles, devices and the audit log (came with Phase 6)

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
- Deleting visitor records. Done in Phase 9.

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

## Phase 7: portals and apps (Prompts 9 to 12)

Administration and reception:

- [x] Dashboards that lead to what needs an answer
- [x] Gates, devices, types of visit, settings, roles and the audit log have screens
- [x] Reception and administration share the screens for visitors and visits ([why](../decisions/ADR-0011-portals-and-visitor-app.md))
- [x] A page that a role may not open says so, also when its address is entered

Visitor app:

- [x] Installs from the browser and keeps nothing about a visit on the phone
- [x] Says when there is no connection, and keeps what was entered
- [x] Phone screens and keyboard use are tested, with accessibility checks

Employee app:

- [x] Answer requests, invite, move and cancel visits, and see who is coming, inside and gone
- [x] An inbox, and messages when a visitor asks, cancels, arrives or leaves
- [x] Push messages name nobody and end with the session ([how](../decisions/ADR-0012-mobile-apps.md))
- [x] Links and opened messages lead to the visit, after the sign-in if need be

Security app:

- [x] A phone is registered, approved by a supervisor, and signed out when revoked
- [x] Scan, compare, decide. No code path leads from a scan to an entry
- [x] A code that stays in view counts once, and so does a confirmation that is repeated
- [x] A scanned code is kept in memory only, for two minutes at most
- [x] Flashlight, and what to do when the camera is not allowed
- [x] Entry and exit without a scan, for those who may
- [x] Visitors inside, activity, and the emergency register, which says when it is out of date
- [x] Lock after a pause, and a clear notice when the server cannot be reached

The mobile apps are tested with Jest and as browser builds against the real API. **Neither has
run on a phone yet.** Push messages are tested up to the request to Expo.

Left out on purpose:

- Reports. They need their own API (Prompt 14).
- Screens for reception desks and access policies. Nothing uses those tables yet.
- Crash reports without personal data, and refusing old app versions. Done in Phase 9.
- Rules for phones that the organization manages, such as an app that cannot be left. Device
  management software sets these from outside.
- Stopping screenshots in the security app.

## Phase 8: notifications, reports and billing (Prompts 13 to 15)

Notifications (Prompt 13):

- [x] Email, SMS, push and WhatsApp behind one interface each. SMS and WhatsApp have no provider yet
- [x] Outbox with retries, a final failed state, and a log for administrators with a second try
- [x] A failed message leaves the visit as it is. Tested with a broken provider
- [x] No second copy after a crash, and none from several workers
- [x] Organizations change what messages about visits say
- [x] Requests, answers, reminders, arrival and departure
- [x] The host and supervisors hear about visitors who stay too long
- [x] Emergency alerts and the all-clear, from the browser and the security app
- [x] Notifications in the browser for employees, reception and administrators

Reports and emergency register (Prompt 14):

- [x] Visitor register for a day or a period, for one visitor, employee, department, location or gate
- [x] Inside now, late departures, visitors without a booking, documents to check
- [x] Declined, cancelled and expired visits, and people who did not come
- [x] Counts by employee, department, location and gate
- [x] Everything at the gates, exceptions, refusals, and the audit log
- [x] CSV, Excel and PDF with an own permission, limits and an audit entry
- [x] Reports show only the places that a role covers
- [x] Emergency register with photo, host, entry time, gate, purpose, late departures and its age
- [x] What to do when GatePass is down: [emergency.md](../operations/emergency.md)

Subscriptions and dedicated deployments (Prompt 15):

- [x] Plans, exceptions for one customer, and trials, defined in a file and with a command
- [x] Limits on employees, locations, gates and operators, also when two people add at once
- [x] Counts of visitors by month and of storage, which never stop anybody
- [x] Days of grace, and what goes on after a subscription ended. Nothing is deleted
- [x] A page for administrators with plan, use and notices
- [x] A copy of all records, also after the end
- [x] Installation and updates on a customer's own server, checked in CI

Left out on purpose:

- Payments and invoices. A payment provider has to be chosen first.
- Real plans and prices. `backend/cmd/provision/plans.example.json` holds samples.
- Access for other programs (`api_access`) and gate hardware. Both can be named in a plan, but neither
  exists yet.

## Phase 9: hardening and deployment (Prompt 16)

- [x] [Security review](../testing/security-review.md) of every area in the prompt, with repairs
- [x] Every operation of the API tried without a session, without a role, and from another organization
- [x] The whole way of a visitor in one test, from booking to report (`e2e/journey.spec.ts`, blueprint 25)
- [x] Visitor details and old messages are deleted on time, and by hand on request
- [x] Measurements, alerts with tests, and a dashboard
- [x] Encrypted backups to another place. CI deletes everything and restores it
- [x] Outdated apps are turned away. Failures of the apps are reported without personal data
- [x] Known faults in modules, packages and images, and secrets in all commits, checked every week
- [x] [Speed](../testing/performance.md) with a year of visits, checked for every pull request
- [x] Runbooks: [deployment](../operations/deployment.md), [dedicated](../operations/dedicated.md),
  [backup](../operations/backup-recovery.md), [monitoring](../operations/monitoring.md),
  [incidents](../operations/incident-response.md), [emergency](../operations/emergency.md)
- [x] [UAT checklist](../testing/uat-checklist.md), [release checklist](../operations/release.md),
  [known limitations](known-limitations.md)
- [x] The tests of the web portals in Firefox and the engine of Safari, for every pull request
- [x] The visitor pages and the security app in Hindi ([ADR-0017](../decisions/ADR-0017-languages.md))
- [x] The web apps in a new look after shadcn/ui, ReUI and React Bits
  ([ADR-0018](../decisions/ADR-0018-look-of-the-web-apps.md))
- [x] The theme that the product owner chose: warm page, pastel tiles, tabs along the top
  ([ADR-0020](../decisions/ADR-0020-pastel-look.md))
- [x] The first page compares the last 4 weeks with the 4 weeks before
- [x] Sign-in with a company account from Microsoft or Google
  ([ADR-0019](../decisions/ADR-0019-company-accounts.md))
- [ ] The same tried with a real directory. Needs a registration at Microsoft or Google (product owner)
- [ ] Company accounts in the mobile apps, and a way to forbid passwords
- [ ] The Hindi texts read by somebody who speaks it well (product owner)
- [ ] External penetration test (product owner)
- [x] Several customers on one server, with a command to add them and manage their plans
  ([several-customers.md](../operations/several-customers.md))
- [ ] The service installed on the server of the product owner. Needs a domain name (product owner)
- [ ] Both apps on real phones, and in the stores. Needs accounts (product owner)
- [ ] User acceptance test with a first customer (product owner)
- [ ] Legal review of notice, periods and identity documents (product owner)

Left out on purpose:

- Traces across programs ([ADR-0016](../decisions/ADR-0016-operations.md)).
- Encrypting stored contacts again with a new key. Old keys have to be kept.
