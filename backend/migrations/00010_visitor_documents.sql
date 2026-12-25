-- +goose Up
-- Where reception registered the visitor. A role limited to a location or company sees
-- the visitors registered there.
ALTER TABLE visitors ADD COLUMN location_id UUID,
    ADD FOREIGN KEY (tenant_id, location_id) REFERENCES locations (tenant_id, id);
CREATE INDEX visitors_location_idx ON visitors (tenant_id, location_id);

-- A visitor uploads before a visitor record exists. Until then the document belongs to the
-- verified contact, so that nobody else can finish, follow or use the upload.
ALTER TABLE visitor_documents
    ADD COLUMN contact_challenge_id UUID,
    ADD COLUMN uploaded_by UUID,
    ADD FOREIGN KEY (tenant_id, contact_challenge_id) REFERENCES contact_challenges (tenant_id, id),
    ADD FOREIGN KEY (tenant_id, uploaded_by) REFERENCES users (tenant_id, id),
    ADD CONSTRAINT document_has_an_owner CHECK (visitor_id IS NOT NULL OR contact_challenge_id IS NOT NULL);
CREATE INDEX visitor_documents_challenge_idx ON visitor_documents (tenant_id, contact_challenge_id)
    WHERE contact_challenge_id IS NOT NULL;

-- A file that was checked can never be swapped for another, and a decision can only be
-- withdrawn by rejecting.
-- +goose StatementBegin
CREATE FUNCTION app.check_document_change() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.scan_status <> OLD.scan_status AND (OLD.scan_status || '>' || NEW.scan_status) NOT IN (
        'awaiting_upload>quarantined', 'awaiting_upload>failed',
        'quarantined>clean', 'quarantined>infected', 'quarantined>failed') THEN
        RAISE EXCEPTION 'a document cannot go from % to %', OLD.scan_status, NEW.scan_status
            USING ERRCODE = 'check_violation', CONSTRAINT = 'document_scan_transition';
    END IF;
    IF NEW.review_status <> OLD.review_status AND (OLD.review_status || '>' || NEW.review_status) NOT IN (
        'pending>verified', 'pending>rejected', 'verified>rejected') THEN
        RAISE EXCEPTION 'a review cannot go from % to %', OLD.review_status, NEW.review_status
            USING ERRCODE = 'check_violation', CONSTRAINT = 'document_review_transition';
    END IF;
    IF OLD.scan_status NOT IN ('awaiting_upload', 'quarantined')
       AND (NEW.object_key, NEW.checksum_sha256, NEW.mime_type, NEW.file_size_bytes)
           IS DISTINCT FROM (OLD.object_key, OLD.checksum_sha256, OLD.mime_type, OLD.file_size_bytes)
       OR OLD.scan_status = 'quarantined' AND NEW.checksum_sha256 IS DISTINCT FROM OLD.checksum_sha256 THEN
        RAISE EXCEPTION 'the file of a checked document cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'document_file_is_final';
    END IF;
    IF OLD.visitor_id IS NOT NULL AND NEW.visitor_id IS DISTINCT FROM OLD.visitor_id THEN
        RAISE EXCEPTION 'a document cannot move to another visitor'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'document_owner_is_final';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER check_document_change BEFORE UPDATE ON visitor_documents
    FOR EACH ROW EXECUTE FUNCTION app.check_document_change();

-- +goose Down
DROP TRIGGER check_document_change ON visitor_documents;
DROP FUNCTION app.check_document_change();
ALTER TABLE visitor_documents DROP COLUMN contact_challenge_id, DROP COLUMN uploaded_by;
ALTER TABLE visitors DROP COLUMN location_id;
