-- +goose Up
CREATE TABLE visitor_organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX visitor_organizations_name_idx ON visitor_organizations (tenant_id, lower(name));
CALL app.protect_tenant_table('visitor_organizations');

CREATE TABLE visitors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    organization_id UUID,
    full_name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    retention_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, organization_id) REFERENCES visitor_organizations (tenant_id, id)
);
CREATE INDEX visitors_name_idx ON visitors (tenant_id, lower(full_name) text_pattern_ops);
CREATE INDEX visitors_retention_idx ON visitors (retention_until) WHERE retention_until IS NOT NULL;
CALL app.protect_tenant_table('visitors', 'SELECT, INSERT, UPDATE, DELETE');

-- Two visitors may share a contact (a family, an office phone), so the lookup is not
-- unique. Matches are suggested to reception and never merged automatically.
CREATE TABLE visitor_contacts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    visitor_id UUID NOT NULL,
    contact_type TEXT NOT NULL CHECK (contact_type IN ('mobile', 'email')),
    encrypted_value BYTEA NOT NULL,
    lookup_hmac BYTEA NOT NULL,
    verified_at TIMESTAMPTZ,
    is_primary BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, visitor_id, contact_type, lookup_hmac),
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES visitors (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX visitor_contacts_lookup_idx ON visitor_contacts (tenant_id, contact_type, lookup_hmac);
CREATE UNIQUE INDEX one_primary_contact_per_visitor ON visitor_contacts (tenant_id, visitor_id) WHERE is_primary;
CALL app.protect_tenant_table('visitor_contacts', 'SELECT, INSERT, UPDATE, DELETE');

CREATE TABLE visitor_photos (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    visitor_id UUID NOT NULL,
    object_key TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    checksum_sha256 BYTEA NOT NULL CHECK (octet_length(checksum_sha256) = 32),
    is_current BOOLEAN NOT NULL DEFAULT true,
    captured_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, object_key),
    CHECK (object_key LIKE 'tenant/' || tenant_id::text || '/%'),
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES visitors (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, captured_by) REFERENCES users (tenant_id, id)
);
CREATE UNIQUE INDEX one_current_photo_per_visitor ON visitor_photos (tenant_id, visitor_id) WHERE is_current;
CALL app.protect_tenant_table('visitor_photos', 'SELECT, INSERT, UPDATE, DELETE');

-- A re-upload is a new row with the same document_group_id and the next version.
-- visitor_id is null while a visitor uploads before their booking is submitted.
CREATE TABLE visitor_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    visitor_id UUID,
    document_group_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
    document_type TEXT NOT NULL
        CHECK (document_type IN ('driving_licence', 'passport', 'voter_id', 'pan', 'aadhaar_masked', 'company_id', 'other')),
    object_key TEXT NOT NULL,
    mime_type TEXT NOT NULL CHECK (mime_type IN ('image/jpeg', 'image/png', 'application/pdf')),
    file_size_bytes BIGINT NOT NULL CHECK (file_size_bytes BETWEEN 1 AND 10485760),
    checksum_sha256 BYTEA CHECK (octet_length(checksum_sha256) = 32),
    scan_status TEXT NOT NULL DEFAULT 'awaiting_upload'
        CHECK (scan_status IN ('awaiting_upload', 'quarantined', 'clean', 'infected', 'failed')),
    review_status TEXT NOT NULL DEFAULT 'pending' CHECK (review_status IN ('pending', 'verified', 'rejected')),
    uploaded_at TIMESTAMPTZ,
    retention_until TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, document_group_id, version),
    UNIQUE (tenant_id, object_key),
    CHECK (object_key LIKE 'tenant/' || tenant_id::text || '/%'),
    -- Nobody may review a file that has not passed the malware scan.
    CHECK (review_status = 'pending' OR scan_status = 'clean'),
    CHECK (scan_status = 'awaiting_upload' OR (uploaded_at IS NOT NULL AND checksum_sha256 IS NOT NULL)),
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES visitors (tenant_id, id)
);
CREATE INDEX visitor_documents_visitor_idx ON visitor_documents (tenant_id, visitor_id);
CREATE INDEX visitor_documents_review_queue_idx ON visitor_documents (tenant_id, uploaded_at)
    WHERE review_status = 'pending' AND scan_status = 'clean' AND deleted_at IS NULL;
CREATE INDEX visitor_documents_retention_idx ON visitor_documents (retention_until) WHERE deleted_at IS NULL;
CALL app.protect_tenant_table('visitor_documents');

CREATE TABLE visitor_document_reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    document_id UUID NOT NULL,
    reviewer_user_id UUID NOT NULL,
    decision TEXT NOT NULL CHECK (decision IN ('verified', 'rejected')),
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (decision <> 'rejected' OR coalesce(trim(reason), '') <> ''),
    FOREIGN KEY (tenant_id, document_id) REFERENCES visitor_documents (tenant_id, id),
    FOREIGN KEY (tenant_id, reviewer_user_id) REFERENCES users (tenant_id, id)
);
CREATE INDEX visitor_document_reviews_document_idx ON visitor_document_reviews (tenant_id, document_id, created_at);
CALL app.protect_tenant_table('visitor_document_reviews', 'SELECT, INSERT');

CREATE TABLE visitor_vehicles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    visitor_id UUID NOT NULL,
    registration_number TEXT NOT NULL,
    vehicle_type TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, visitor_id, registration_number),
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES visitors (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX visitor_vehicles_registration_idx ON visitor_vehicles (tenant_id, registration_number);
CALL app.protect_tenant_table('visitor_vehicles', 'SELECT, INSERT, UPDATE, DELETE');

CREATE TABLE visitor_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    name TEXT NOT NULL,
    requires_document BOOLEAN NOT NULL DEFAULT true,
    requires_photo BOOLEAN NOT NULL DEFAULT false,
    default_validity_minutes INTEGER NOT NULL DEFAULT 480 CHECK (default_validity_minutes BETWEEN 1 AND 10080),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX visitor_categories_name_idx ON visitor_categories (tenant_id, lower(name));
CALL app.protect_tenant_table('visitor_categories');

-- A watchlist entry names a known visitor, or a contact not yet seen.
CREATE TABLE visitor_restrictions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants (id),
    visitor_id UUID,
    contact_hmac BYTEA,
    restriction_type TEXT NOT NULL CHECK (restriction_type IN ('blocked', 'watch')),
    reason TEXT NOT NULL CHECK (coalesce(trim(reason), '') <> ''),
    created_by UUID NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ends_at TIMESTAMPTZ,
    lifted_at TIMESTAMPTZ,
    lifted_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (visitor_id IS NOT NULL OR contact_hmac IS NOT NULL),
    CHECK (ends_at IS NULL OR ends_at > starts_at),
    CHECK ((lifted_at IS NULL) = (lifted_by IS NULL)),
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES visitors (tenant_id, id),
    FOREIGN KEY (tenant_id, created_by) REFERENCES users (tenant_id, id),
    FOREIGN KEY (tenant_id, lifted_by) REFERENCES users (tenant_id, id)
);
CREATE INDEX visitor_restrictions_visitor_idx ON visitor_restrictions (tenant_id, visitor_id) WHERE lifted_at IS NULL;
CREATE INDEX visitor_restrictions_contact_idx ON visitor_restrictions (tenant_id, contact_hmac) WHERE lifted_at IS NULL;
CALL app.protect_tenant_table('visitor_restrictions');

-- +goose Down
DROP TABLE visitor_restrictions, visitor_categories, visitor_vehicles, visitor_document_reviews,
    visitor_documents, visitor_photos, visitor_contacts, visitors, visitor_organizations;
