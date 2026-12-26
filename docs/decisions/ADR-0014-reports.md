# ADR-0014: Reports and exports

Status: accepted.

## One table for everything

A report is a list of columns and rows of text. The same rows go to the screen, CSV, Excel and PDF,
so these cannot differ. A new report is one query and one entry in
`backend/internal/report/report.go`; the apps show it without a change.

Times are written as clocks at the location of the visit show them, and a day is a day at that location.
Only the audit log uses UTC, because it belongs to no location.

## Reading and taking out are two permissions

`report.read` shows a report for the places that a role covers. `report.export` makes a file of it,
and by default only administrators have it. Someone whose two permissions cover different
places gets only the places of the second in a file. The audit log needs `audit.read` as well.

Against taking out too much:

- A report covers up to 92 days. A file holds up to 10,000 rows, a PDF up to 1,000.
- A person can make 20 files an hour.
- Contacts, documents and photographs are in no report.
- The audit log records who made which file, with the period, the filters and the number of rows.
  This is written before the file leaves.
- Excel and PDF files say who made them, when, and that they hold personal data.

## Files are not kept

The blueprint asks for exports that are limited in time. The file is the answer to one
request. It is not stored, so there is no link that could be shared, found or forgotten. With
the limits above it takes well under a few seconds. If larger exports are needed one day, they
need a job, private storage and links that end.

## Files are safe to open

Visitors choose their own names. A cell in a CSV file that would start a formula gets an
apostrophe in front. In Excel files text is stored as text and never as a formula.
