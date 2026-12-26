-- Puts at least one row in every table that has a tenant_id column. The isolation test
-- fails when a table is missing here, so a new table cannot be forgotten.
CREATE FUNCTION seed_tenant(p_slug TEXT) RETURNS UUID
LANGUAGE plpgsql AS $$
DECLARE
    t UUID := gen_random_uuid();
    hash BYTEA := sha256(convert_to(p_slug, 'UTF8'));
    plan UUID; sub UUID; co UUID; loc UUID; bld UUID; dep UUID; emp UUID; gate UUID; desk UUID;
    usr UUID; dev UUID; ses UUID; rol UUID; urole UUID; org UUID; vis UUID; doc UUID; cat UUID;
    bk UUID; bv UUID; tpl UUID; ver UUID; pass UUID; pol UUID; visit UUID; ev UUID; outbox UUID;
BEGIN
    INSERT INTO tenants (id, slug, name) VALUES (t, p_slug, p_slug);
    INSERT INTO tenant_settings (tenant_id) VALUES (t);
    INSERT INTO tenant_domains (tenant_id, domain) VALUES (t, p_slug || '.example');
    INSERT INTO subscription_plans (code, name, monthly_price) VALUES (p_slug, p_slug, 1) RETURNING id INTO plan;
    INSERT INTO subscriptions (tenant_id, plan_id, status, current_period_start, current_period_end)
        VALUES (t, plan, 'active', now(), now() + interval '1 month') RETURNING id INTO sub;
    INSERT INTO subscription_entitlements (tenant_id, subscription_id, entitlement_key, limit_value) VALUES (t, sub, 'max_gates', 1);
    INSERT INTO usage_counters (tenant_id, metric, period_start) VALUES (t, 'visitors', current_date);
    INSERT INTO billing_customers (tenant_id, provider, provider_customer_id) VALUES (t, 'test', p_slug);
    INSERT INTO billing_invoices (tenant_id, subscription_id, invoice_number, status, subtotal) VALUES (t, sub, p_slug, 'open', 1);

    INSERT INTO companies (tenant_id, name) VALUES (t, 'Company') RETURNING id INTO co;
    INSERT INTO locations (tenant_id, company_id, name) VALUES (t, co, 'Location') RETURNING id INTO loc;
    INSERT INTO buildings (tenant_id, location_id, name) VALUES (t, loc, 'Building') RETURNING id INTO bld;
    INSERT INTO floors (tenant_id, building_id, name) VALUES (t, bld, 'Floor');
    INSERT INTO departments (tenant_id, company_id, name) VALUES (t, co, 'Department') RETURNING id INTO dep;
    INSERT INTO employees (tenant_id, company_id, department_id, full_name) VALUES (t, co, dep, 'Employee') RETURNING id INTO emp;
    INSERT INTO employee_location_assignments (tenant_id, employee_id, location_id) VALUES (t, emp, loc);
    INSERT INTO gates (tenant_id, location_id, name, gate_type) VALUES (t, loc, 'Gate', 'both') RETURNING id INTO gate;
    INSERT INTO reception_desks (tenant_id, location_id, name) VALUES (t, loc, 'Desk') RETURNING id INTO desk;

    INSERT INTO users (tenant_id, employee_id, display_name) VALUES (t, emp, 'User') RETURNING id INTO usr;
    INSERT INTO user_identities (tenant_id, user_id, identity_type, value) VALUES (t, usr, 'email', 'user@example.com');
    INSERT INTO company_sign_in (tenant_id, provider, directory, client_id, client_secret_ciphertext) VALUES (t, 'google', 'example.com', 'id', hash);
    INSERT INTO registered_devices (tenant_id, location_id, name, platform, credential_hash, registered_by)
        VALUES (t, loc, 'Phone', 'android', hash, usr) RETURNING id INTO dev;
    INSERT INTO user_sessions (tenant_id, user_id, client_type, expires_at) VALUES (t, usr, 'web', now() + interval '1 hour') RETURNING id INTO ses;
    INSERT INTO refresh_tokens (tenant_id, session_id, token_hash, expires_at) VALUES (t, ses, hash, now() + interval '1 hour');
    INSERT INTO mfa_factors (tenant_id, user_id, secret_ciphertext) VALUES (t, usr, hash);
    INSERT INTO user_action_tokens (tenant_id, user_id, purpose, token_hash, expires_at) VALUES (t, usr, 'invitation', hash, now() + interval '1 hour');
    INSERT INTO roles (tenant_id, key, name) VALUES (t, 'role', 'Role') RETURNING id INTO rol;
    INSERT INTO role_permissions (tenant_id, role_id, permission_key) VALUES (t, rol, 'gate.scan');
    INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES (t, usr, rol) RETURNING id INTO urole;
    INSERT INTO role_scopes (tenant_id, user_role_id, gate_id) VALUES (t, urole, gate);
    INSERT INTO contact_challenges (tenant_id, contact_type, contact_hmac, code_hmac, expires_at) VALUES (t, 'email', hash, hash, now() + interval '1 hour');

    INSERT INTO visitor_organizations (tenant_id, name) VALUES (t, 'Visitor Co') RETURNING id INTO org;
    INSERT INTO visitors (tenant_id, organization_id, full_name) VALUES (t, org, 'Visitor') RETURNING id INTO vis;
    INSERT INTO visitor_contacts (tenant_id, visitor_id, contact_type, encrypted_value, lookup_hmac) VALUES (t, vis, 'mobile', hash, hash);
    INSERT INTO visitor_photos (tenant_id, visitor_id, object_key, mime_type, checksum_sha256)
        VALUES (t, vis, 'tenant/' || t || '/visitor-photos/1', 'image/jpeg', hash);
    INSERT INTO visitor_documents (tenant_id, visitor_id, document_type, object_key, mime_type, file_size_bytes, checksum_sha256, scan_status, uploaded_at)
        VALUES (t, vis, 'passport', 'tenant/' || t || '/visitor-documents/1', 'image/png', 1, hash, 'clean', now()) RETURNING id INTO doc;
    INSERT INTO visitor_document_reviews (tenant_id, document_id, reviewer_user_id, decision) VALUES (t, doc, usr, 'verified');
    INSERT INTO visitor_vehicles (tenant_id, visitor_id, registration_number) VALUES (t, vis, 'KA01AB1234');
    INSERT INTO visitor_categories (tenant_id, name) VALUES (t, 'Guest') RETURNING id INTO cat;
    INSERT INTO visitor_restrictions (tenant_id, visitor_id, restriction_type, reason, created_by) VALUES (t, vis, 'watch', 'Test', usr);

    INSERT INTO visitor_bookings (tenant_id, visitor_id, employee_id, location_id, category_id, source, purpose, scheduled_start, scheduled_end, status, submitted_at, decided_at)
        VALUES (t, vis, emp, loc, cat, 'online', 'Meeting', now(), now() + interval '1 hour', 'approved', now(), now()) RETURNING id INTO bk;
    INSERT INTO booking_visitors (tenant_id, booking_id, visitor_id, is_primary, identity_review_status) VALUES (t, bk, vis, true, 'not_required') RETURNING id INTO bv;
    INSERT INTO booking_approvals (tenant_id, booking_id, approver_employee_id, expires_at) VALUES (t, bk, emp, now() + interval '1 day');
    INSERT INTO booking_status_history (tenant_id, booking_id, to_status) VALUES (t, bk, 'approved');
    INSERT INTO booking_attachments (tenant_id, booking_visitor_id, document_id) VALUES (t, bv, doc);
    INSERT INTO booking_reschedule_requests (tenant_id, booking_id, requested_by, previous_start, previous_end, proposed_start, proposed_end)
        VALUES (t, bk, 'visitor', now(), now() + interval '1 hour', now(), now() + interval '2 hours');
    INSERT INTO pass_templates (tenant_id, name) VALUES (t, 'Template') RETURNING id INTO tpl;
    INSERT INTO pass_template_versions (tenant_id, template_id, version, layout) VALUES (t, tpl, 1, '{}') RETURNING id INTO ver;
    INSERT INTO visitor_passes (tenant_id, booking_id, booking_visitor_id, template_version_id, pass_number, token_hash, valid_from, valid_until)
        VALUES (t, bk, bv, ver, 'P-1', hash, now(), now() + interval '1 hour') RETURNING id INTO pass;
    INSERT INTO pass_issuance_history (tenant_id, pass_id, action) VALUES (t, pass, 'issued');

    INSERT INTO gate_devices (tenant_id, gate_id, device_type, name, adapter) VALUES (t, gate, 'qr_scanner', 'Scanner', 'test');
    INSERT INTO gate_device_assignments (tenant_id, device_id, gate_id, assigned_by) VALUES (t, dev, gate, usr);
    INSERT INTO access_policies (tenant_id, name) VALUES (t, 'Policy') RETURNING id INTO pol;
    INSERT INTO access_policy_rules (tenant_id, policy_id, effect) VALUES (t, pol, 'allow');
    UPDATE visitor_passes SET status = 'consumed' WHERE id = pass;
    INSERT INTO visit_sessions (tenant_id, booking_id, booking_visitor_id, pass_id, location_id, checked_in_at, checked_in_gate_id)
        VALUES (t, bk, bv, pass, loc, now(), gate) RETURNING id INTO visit;
    INSERT INTO gate_events (tenant_id, event_type, direction, decision_code, visit_session_id, booking_id, pass_id, gate_id, operator_user_id)
        VALUES (t, 'entry', 'entry', 'OK', visit, bk, pass, gate, usr) RETURNING id INTO ev;
    INSERT INTO emergency_alerts (tenant_id, location_id, kind, message, sent_by, idempotency_key, staff, visitors, created_at)
        VALUES (t, loc, 'emergency', 'Leave', usr, 'key-of-the-alert', 1, 1, now());
    INSERT INTO gate_event_reviews (tenant_id, gate_event_id, reviewer_user_id, outcome) VALUES (t, ev, usr, 'accepted');

    INSERT INTO audit_logs (tenant_id, actor_type, action, resource_type) VALUES (t, 'system', 'test', 'test');
    INSERT INTO outbox_events (tenant_id, event_type) VALUES (t, 'test') RETURNING id INTO outbox;
    INSERT INTO notification_templates (tenant_id, event_type, channel, body) VALUES (t, 'test', 'email', 'Body');
    INSERT INTO notifications (tenant_id, user_id, event_type, title, body) VALUES (t, usr, 'test', 'Title', 'Body');
    INSERT INTO notification_deliveries (tenant_id, outbox_event_id, channel, provider, attempt, status) VALUES (t, outbox, 'email', 'test', 1, 'sent');
    INSERT INTO push_tokens (tenant_id, user_id, session_id, token, platform) VALUES (t, usr, ses, p_slug, 'ios');
    INSERT INTO webhook_endpoints (tenant_id, url, secret_ciphertext, event_types) VALUES (t, 'https://example.com', hash, '{test}');
    INSERT INTO webhook_deliveries (tenant_id, endpoint_id, outbox_event_id, attempt) VALUES (t, gen_random_uuid(), outbox, 1);
    INSERT INTO idempotency_keys (tenant_id, actor, key, operation, request_hash, expires_at) VALUES (t, 'user', '12345678', 'test', hash, now() + interval '1 day');
    INSERT INTO consent_records (tenant_id, visitor_id, purpose, notice_version) VALUES (t, vis, 'visit', 1);
    INSERT INTO privacy_requests (tenant_id, visitor_id, request_type) VALUES (t, vis, 'access');
    INSERT INTO data_retention_jobs (tenant_id, data_class, cutoff) VALUES (t, 'documents', now());
    INSERT INTO data_exports (tenant_id, requested_by, object_key, created_at) VALUES (t, usr, 'tenant/' || t || '/data-exports/1.zip', now());
    RETURN t;
END
$$;
