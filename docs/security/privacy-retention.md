# Privacy and retention

What GatePass keeps about visitors and for how long. This describes the software. It is
**not legal advice and claims no compliance** with any law; the periods need a review by
counsel before launch.

| Data | Kept | Then |
| --- | --- | --- |
| Identity documents | 90 days after upload, or until the visit has ended if that is later. Administrators can change it under Organization | The file is deleted. The record of its type, versions and decisions stays |
| Uploads that were never finished, or not used for a booking | 1 day | Deleted |
| Infected, damaged or wrong files | Not at all | Deleted right after the check |
| Visitor details: name, contacts, organization, vehicles and photograph | 365 days after the last visit. Administrators can change it under Organization | Deleted by a daily job. Past visits stay and say "Deleted visitor" |
| Messages in the inbox of an employee, which name visitors | 90 days, or until a visitor in them is deleted | Deleted |
| Hash of a number or address that received a code | 30 days | Deleted |
| A replaced photograph | Not at all | Deleted within seconds |
| Bookings, their purpose and comments | No limit yet | To decide with the legal review |
| Passes and their history, with the remarks of staff | No limit yet | To decide with the legal review |
| Entries, exits and refused scans | No limit yet | To decide with the legal review |
| Restriction list with its reasons, past entries too | No limit yet | To decide with the legal review |
| Audit log | No limit yet | To decide with the legal review |
| Sign-ins of employees, with address and browser | No limit yet | To decide with the legal review |

A changed period applies to documents and visits that are added afterwards.

## Deleting visitors

The worker looks once a day at every organization (`internal/privacy`) and records each run in
`data_retention_jobs`. Somebody who is inside, has a visit ahead or is on the restriction list
stays until that is over.

An administrator (`visitor.delete`) can delete the details of one visitor at once, for somebody
who asks for it. The same conditions apply. The audit log says who did it, not whom it was about.

Two things stay: free text that staff wrote, such as the purpose of a visit or the reason for a
restriction, and copies of the data in backups until those expire. After a restore, the next daily
run deletes again whatever was due. What an administrator deleted by hand has to be deleted
again: the audit log of the lost time cannot tell, so note such requests elsewhere.

## Telling the visitor

Administrators write a privacy notice under Organization. Visitors accept it before they send
a request or a document, and GatePass records which version they accepted and when. Without a
notice, nothing is asked. GatePass supplies no text: what it must say is a legal question.

## Collecting less

- No field asks for an identity number, and none is stored. The number is only in the
  picture of the document.
- Aadhaar is never required. Reception is asked to hide all but the last four digits.
  GatePass cannot tell whether they did.
- A mobile number or an email address is enough. Administrators can allow visitors who have
  neither.
- Mobile numbers and email addresses are encrypted. They are found through a keyed hash, so
  only a whole number or address can be searched.
- Lists hide most of a number or address. People who only read visitor records never see
  the rest.
- The code of a pass contains no personal data. The page behind it shows a name, host and place
  while the pass is good, and none of them afterwards. A saved or printed pass keeps them.
- The restriction list keeps a hash and a hint such as `t•••@example.com`, not the contact. The
  reason is a free text about a person: administrators should write only what is needed.
- The emergency register shows names and photographs of visitors who are inside, to reception and
  guards. Printed copies have to be destroyed by whoever printed them.
- The audit log says which fields of a visitor changed, never what they contained, because
  it can never be erased.

## Duplicates

Reception sees visitors with the same mobile number, email address or name while typing.
GatePass never merges two people: families share phones and strangers share names.
