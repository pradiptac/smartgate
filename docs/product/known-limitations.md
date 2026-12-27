# Known limitations

What GatePass does not do, or does not do yet. For whoever sells, installs or accepts it.

## Has to be decided or provided before customers use it

| Missing | Effect until then |
| --- | --- |
| SMS provider and, in India, DLT registration | **No text messages.** Visitors verify an email address |
| WhatsApp business account and approved templates | The channel is off |
| Apple, Google, Firebase and Expo accounts | The mobile apps exist as source code only. **They have never run on a phone** |
| A server and a domain name | The service for several customers is not installed anywhere. It is [ready for one server](../operations/several-customers.md): when that is down, all customers wait |
| External penetration test | Only our own [review](../testing/security-review.md) |
| Legal review | Periods for bookings, entries and the audit log have no limit. The privacy notice has no text |
| Payment provider, limits and prices | Plans are assigned by hand; the numbers are samples |

## At the gate

- **Nothing works without a connection to the server.** That is on purpose: a gate cannot know offline whether a pass
  was used or withdrawn. The paper procedure is in [emergency.md](../operations/emergency.md).
- Reports open on today by the clock of the computer. Who reads them far from the location may have to change the day.
- A pass is good for one entry. Who goes out for lunch needs a new one.
- GatePass opens no doors or barriers. The guard does.
- The guard compares the face with the photograph. GatePass recognizes no faces.
- The emergency register lists visitors, not employees.

## Identity and privacy

- Reception looks at documents. GatePass checks neither their authenticity nor the number with any authority.
- Companions are known by name only, so the restriction list finds them only if reception does.
- Text that staff write about a visitor stays when the visitor's details are deleted.
- Backups hold deleted details until they expire, up to 5 weeks.
- GatePass helps with data protection and does not make an organization compliant with any law.

## Technology

- No connection to calendars, HR systems or access control. There is no public API for customers yet.
- Sign-in with a company account works with Microsoft Entra and Google Workspace, in the administration and reception
  apps. **The mobile apps still need a password**, and an organization cannot forbid passwords. It was tested with a
  stand-in and not yet with a real Microsoft or Google directory.
- Company accounts do not create or remove people. Whoever leaves has to be deactivated in GatePass too.
- The visitor pages and the security app are in English and Hindi. Everything else is in English: reception,
  administration, the employee app, text messages, emails and the printed pass.
- **Nobody who speaks Hindi well has checked the Hindi texts yet.** That has to happen before visitors see them.
- An organization writes its privacy notice in one language. Its Hindi readers see that same text.
- Names in Indian scripts print correctly.
- The tests of the web portals run in Chromium, Firefox and the engine of Safari. No real iPhone or Mac was used yet.
- The oldest browsers it can work in are Safari 16.4 (2023), Chrome 111 (2023) and Firefox 128 (2024).
- One dedicated server has no standby. If it breaks, a restore takes hours.
- A key for contacts can be replaced, but older contacts stay with the old key.
- Traces across programs are not produced; logs and measurements are.
