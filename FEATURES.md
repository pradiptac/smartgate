# What GatePass 360 does

Everything here is built and tested. What is missing is in [known limitations](docs/product/known-limitations.md), and
the order of the work in the [checklist](docs/product/implementation-checklist.md). For programmers: [API.md](API.md).

**No customer uses GatePass yet.** Text messages and WhatsApp have no provider, and the two phone apps have not run on a
real phone.

| For                               | Where                                                                          |
| --------------------------------- | ------------------------------------------------------------------------------ |
| [Visitors](#visitors)             | A web page that can be installed on a phone. English and Hindi                 |
| [Employees](#employees)           | The employee app, or the administration pages in a browser                     |
| [Reception](#reception)           | A web app for the desk                                                         |
| [Security](#security)             | The security app on a phone (English and Hindi), or the gate page in a browser |
| [Administrators](#administrators) | A web app                                                                      |

## The way of a visit

1. A visitor asks for a visit, an employee invites somebody, or reception books for a person at the desk.
2. The person to meet approves or declines. Invitations are approved from the start.
3. Everybody on the visit gets a pass with a QR code.
4. The guard scans the pass, compares the person with the photo and lets them in.
5. The guard scans again when they leave. That completes the visit.

## Visitors

- Ask for a visit: location, person to meet, time, type of visit, purpose, and up to 10 people who come along.
- Find the person to meet by name. Contact details of employees are never shown.
- Confirm a mobile number or an email address with a code. No account and no password.
- Add an identity document with the request or later, as PDF, JPEG or PNG. Every file is checked for malware.
- Accept the privacy notice of the organization before anything is sent.
- Follow the visit with a link, move it or call it off.
- Open the pass on the phone, or save it as a PDF.
- Get messages about approval, changes and passes, and a reminder before the visit.
- Pages say when there is no connection and keep what was entered. They keep nothing about a visit on the phone.

## Employees

- Approve or decline requests, with a comment. Only the person to meet can answer.
- Invite visitors, move visits and cancel them.
- See **Your visitors**: who is coming, who is inside and who has left.
- Get **Notifications** in the app, by push and by email when somebody asks, cancels, arrives, leaves or stays too long.
  Push messages name nobody.

## Reception

- **Today**: who is expected, who waits for an answer and who is inside. Each number also shows the last 4 weeks and how much
  that is more or less than in the 4 weeks before.
- **Register visitor**: with a photo, and a hint when the person may be registered already.
- **Visitors**: search, change, confirm contacts, and see documents and earlier visits.
- **Visits**: search by name, contact or pass number, book for somebody at the desk, move and cancel.
- **Documents to review**: verify or reject identity documents. Every opened file is recorded.
- **Passes**: find, replace, withdraw and print, also as a visitor card once the identity was checked.
- **Gate**, **Reports** and **Emergency register**, for those whose role includes them.

## Security

- Scan a pass with the camera or a code reader. A scan alone lets nobody in: the guard sees photo, host, purpose and
  times, and then decides.
- A clear reason for every refusal: expired, too early, already used, withdrawn, wrong location, on the restriction list
  and others.
- Entry and exit without a scan, for supervisors, with a reason. No other check is skipped.
- Each phone or browser has to be approved for its gates (**Gate devices**) and can be shut out at once.
- See who is inside, and the **Gate activity**.
- **Emergency register**: everybody inside by location, with photo and host, to print. It says how old it is.
- Send an emergency alert and the all-clear to everybody at a location.
- The app locks after a pause and says when the server cannot be reached. Without a connection nobody is let in through
  GatePass.

## Administrators

**Dashboard** shows the same numbers as **Today** at reception, and leads to what needs an answer. The other pages:

| Page                                                              | What it is for                                                                                                                                                |
| ----------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **All visits**, **Visitors**, **Documents to review**, **Passes** | The same as at reception. Answer a request, with a reason, when the person to meet cannot. Delete a visitor's details on request                              |
| **Reports**                                                       | See [below](#reports)                                                                                                                                         |
| **Restrictions**                                                  | People who may not come in. Checked when booking, approving, issuing passes and at the gate. Withdraws their passes                                           |
| **All gates**, **Devices**, **Activity**                          | Gates and their direction, approved devices, and what happened at the gates                                                                                   |
| **Employees**                                                     | Add, change, import from a CSV file, invite, suspend, deactivate                                                                                              |
| **Roles**                                                         | Built-in and own roles. A role can be limited to a company, location, department or gate                                                                      |
| **Organization**                                                  | Companies, locations, buildings, floors and departments                                                                                                       |
| **Settings**                                                      | Types of visit, rules for booking, the privacy notice, how long passes work, how long details and documents are kept, designs of passes, and company accounts |
| **Messages**                                                      | What was sent, failed messages to try again, and own wording for messages about visits                                                                        |
| **Plan and data**                                                 | The plan, what is used of it, and a copy of all records                                                                                                       |
| **Audit log**                                                     | Who changed what and when, and who opened which document                                                                                                      |

## Reports

On screen, or as CSV, Excel or PDF for those who may export. Everybody sees only the places that their role covers.

- Visitor register, by day, visitor, employee, department, location or gate
- Inside now
- Visitors without a booking
- Left late
- Visits that did not happen
- Documents to check
- Visits by person to meet
- Visits by department
- Visits by location
- Traffic by gate
- Everything at the gates
- Without a scan
- Refused at the gate
- Audit log

## Signing in

- With a work email address or a mobile number and a password. People get an invitation and choose the password themselves.
- With a company account from Microsoft or Google, in the web apps. Tried with a stand-in, not yet with a real directory.
- Two-step verification with an authenticator app. Required for administrators, and for any role that asks for it.
- **Your account** shows where somebody is signed in, and can end those sessions.

## Privacy and safety

- The data of each organization is kept apart by the database itself.
- Contacts are encrypted, and partly hidden for those who may not change them.
- Codes on passes hold no personal data. GatePass stores only a fingerprint of them.
- Identity documents, visitor details and messages are deleted when their time is over.
- GatePass helps with data protection. It does not make an organization compliant with any law.

## Plans and running it

- Plans with limits on employees, locations, gates and operators, trials, and days of grace after the end. People with a
  pass can still come in and leave. Payments are not built.
- Many organizations on [one shared server](docs/operations/several-customers.md), each with its own plan, or one organization on its
  [own server](docs/operations/dedicated.md). New organizations are added with a command; they cannot sign up by themselves.
- Encrypted [backups](docs/operations/backup-recovery.md), [monitoring](docs/operations/monitoring.md) with alerts, and a
  paper procedure for [emergencies](docs/operations/emergency.md).
