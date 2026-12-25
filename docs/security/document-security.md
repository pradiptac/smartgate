# Document security

How identity documents and photographs are protected. The reasons for the design are in
[ADR-0007](../decisions/ADR-0007-files-and-scanning.md).

| Rule | How | Test |
| --- | --- | --- |
| Nobody reaches a file without permission | Private bucket. Links are signed after a permission and scope check | `TestDocumentAccess`, `TestFilesCanOnlyBeReadWithALink` |
| No permanent address | A document link works for 1 minute, a photo link for 5. The API never returns a key | `TestDocumentFromUploadToReview` |
| Every look is recorded | Each link to a document is an entry in the audit log, with person, time and address | `TestDocumentFromUploadToReview` |
| Only PDF, JPEG and PNG up to 10 MB | Checked when announced, by the signed link, and by the first bytes of the file | `TestOnlyDocumentsAreAccepted`, `TestUploadLinkIsGoodForOneFileOnly` |
| No malware | Quarantine until the scanner says clean. Infected files are deleted | `TestMalwareIsNeverShown`, `reception.spec.ts` with real ClamAV |
| A scanner that is down lets nothing through | An error is never clean | `TestScannerOutage`, `malware_test.go` |
| What was checked is what is shown | Checksum, and a final key that no upload link knows | `TestFileCannotBeSwappedAfterTheUpload` |
| A visitor reaches only their own uploads | The verified contact or the link to the booking owns the upload. Nobody can read it back | `TestVisitorUploadsDocuments`, `booking_test.go` |
| Photographs carry nothing hidden | Decoded and written again | `TestVisitorPhoto` |

## Who may do what

| | Upload | Open | Verify or reject |
| --- | --- | --- | --- |
| Administrator, Reception | Yes | Yes | Yes |
| Visitor with a verified contact | Own, for a booking | No | No |
| HR, Security, Auditor, Employee | No | No | No |

A receptionist who is limited to a location sees the visitors who were registered there or
have a booking there, and their documents. Identity is reviewed again for every visit.

## Known limits

- A scanner finds known malware only, and cannot look inside a PDF with a password.
  Reviewers should reject a document that asks for one.
- Whoever has a link can use it until it ends. That is why it ends after a minute.
- Somebody who may open a document can photograph the screen. The audit log shows who
  opened it.
- The bucket must encrypt what it stores. The storage service does that, not GatePass.
- Reviewing is a person looking at a picture. GatePass does not check a document with the
  authority that issued it.
