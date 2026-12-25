# ADR-0007: Files and malware scanning

Status: accepted

## Storage

Files live in one private S3-compatible bucket. PostgreSQL holds their keys, checksums and
state. MinIO, which the blueprint names, no longer publishes images, so development and
tests use VersityGW, which speaks the same protocol. Production can use Amazon S3 or any
compatible service.

## Uploading an identity document

1. The API records the document and signs a link for one key, one type and one exact size.
   The link works for 10 minutes.
2. The browser sends the file straight to the storage, into quarantine.
3. The browser calls `complete`. The API reads the file, compares its size and first bytes
   with what was announced and stores its SHA-256.
4. The worker reads it again, compares the checksum, scans it and writes the bytes it
   scanned to the final key. No upload link has ever pointed there, so a file cannot be
   swapped after its check.

A file counts as clean only when the scanner says so. While the scanner is down the file
stays in quarantine and the worker keeps trying for about half a day; then it is refused.
Nobody can open or review a file that is not clean.

The scanner is ClamAV. It needs more than 1 GB of memory, so development runs without it
and recognizes only the EICAR test file. Every other environment refuses to start the
worker without `GATEPASS_CLAMAV_ADDRESS`.

## Photographs are different

A photograph goes through the API and not through quarantine. The API decodes it and
writes a new JPEG, so only pixels survive: no location data and nothing that is not a
picture. This departs from the presigned upload in blueprint 14. It is safe because a photo
is at most 2 MB, and it shows the photo at once.

## Versions, not changes

Uploading again adds a version to the same document. The database refuses to change the
file of a checked document or to turn a rejection into an approval. A verified document
can still be rejected, for example when it turns out to be forged.

## Deletion

Starting an upload schedules its deletion in the outbox. When the time comes, the worker
looks at the document again: it deletes what was abandoned or has reached the end of its
retention period, and otherwise comes back later. There is no nightly job to forget. An
event that waits for months survives restarts, because it is a row in the database.

Files are scanned by a second loop in the worker, so a slow scan never delays a sign-in
code.
