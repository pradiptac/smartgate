# GatePass 360

## Complete Product Architecture and Claude Code Development Blueprint

**Document type:** Product Requirements + Technical Architecture +
Implementation Specification\
**Version:** 1.0\
**Date:** 25 December 2026\
**Product:** GatePass 360 -- Visitor Management and Digital Gate Pass
Platform\
**Target:** Small offices through large enterprise campuses\
**Deployment:** Multi-tenant SaaS and dedicated deployment\
**Primary stack:** Go, PostgreSQL, Next.js, React Native Expo, Redis,
S3-compatible object storage

------------------------------------------------------------------------

# 1. Executive Summary

GatePass 360 is a commercial-grade Visitor Management System (VMS) for
organizations that need to register visitors, obtain meeting-person
approval, verify identity documents, issue digital QR passes, authorize
entry and record exit.

The product must support a small office with one reception desk as well
as a large enterprise with multiple companies, branches, buildings,
departments, reception desks and gates.

The platform has four user-facing applications:

1.  **Admin and Reception Web Portal:** Next.js.
2.  **Employee Mobile Application:** React Native + Expo.
3.  **Security Mobile Application:** React Native + Expo.
4.  **Visitor Portal/PWA:** Next.js, mobile-first and no mandatory app
    installation.

A shared Go backend provides business logic and a PostgreSQL database
stores transactional data. Redis is used for caching, rate limiting and
background job coordination. S3-compatible storage stores identity
documents, visitor photographs and generated passes.

The initial release is QR-first and software-only. Hardware integration
must be possible later through a provider-neutral adapter interface. Do
not couple core visitor workflows to a particular scanner, access
controller or printer vendor.

## 1.1 Product principles

-   Visitor identity is not the same as a visit or a gate pass.
-   A visitor can have multiple visits, each with independent approval
    and access history.
-   Visitor contact can be a verified mobile number **or** a verified
    email address. Neither should be universally mandatory if a tenant
    permits reception-created visitors.
-   Uploaded identity proof requires manual reception verification in
    the first release.
-   Only the designated meeting person approves a standard visitor
    request.
-   Approval does not itself authorize physical entry. Gate validation
    and security authorization remain separate.
-   Entry and exit are separate, auditable events. Exit is recorded by
    QR scan at an exit gate.
-   Visitor app installation is not required.
-   QR codes contain no personal information and are not treated as
    bearer authorization without server-side checks.
-   Tenant isolation is enforced in application code and PostgreSQL.
-   Dedicated deployment uses the same product codebase and migration
    path as SaaS.
-   Small customers should not be forced to configure enterprise
    complexity.

------------------------------------------------------------------------

# 2. Finalized Product Decisions

  -----------------------------------------------------------------------
  Area                                Decision
  ----------------------------------- -----------------------------------
  Visitor identity                    Mobile number or email

  Contact verification                OTP or verification link, based on
                                      selected channel

  ID proof                            Upload + manual reception
                                      verification

  Approval                            Meeting person approval

  Entry                               QR scan, server validation and
                                      security authorization

  Exit                                QR scan at exit gate

  Employee mobile                     Dedicated Expo app

  Security mobile                     Dedicated Expo app

  Visitor app                         Next.js PWA

  Web portal                          Next.js

  Backend                             Go modular monolith

  Database                            PostgreSQL

  Cache / job coordination            Redis

  File storage                        S3-compatible private object
                                      storage

  Deployment                          Multi-tenant SaaS + dedicated

  Hardware                            Software-first, adapter-based
                                      integration later

  API                                 Versioned REST API with OpenAPI

  Authentication                      Secure access/refresh token model,
                                      MFA for privileged roles

  Initial architecture                Modular monolith, not microservices
  -----------------------------------------------------------------------

## 2.1 Product terminology

Use these terms consistently in code, APIs and UI:

-   **Tenant:** A customer account in the SaaS platform.
-   **Company:** A legal or operating company under a tenant.
-   **Location:** A branch, office or campus.
-   **Building / Floor:** Physical subdivisions of a location.
-   **Department:** Organizational department.
-   **Employee:** A person working for the customer organization.
-   **User:** An authenticated account.
-   **Visitor:** A reusable visitor identity record.
-   **Booking:** A request or appointment for a particular visit.
-   **Approval:** A decision by the meeting person.
-   **Pass:** A time-bound digital authorization credential associated
    with a booking.
-   **Gate:** A controlled entry or exit point.
-   **Gate event:** An immutable record of a scan and resulting
    entry/exit decision.
-   **Device:** A registered reception/security device.
-   **Visit session:** The period between successful check-in and
    checkout.

Do not use `visitor` and `booking` interchangeably.

------------------------------------------------------------------------

# 3. Scope and Product Modules

## 3.1 Platform and SaaS administration

-   Platform dashboard.
-   Tenant onboarding and provisioning.
-   Tenant suspension/reactivation.
-   Reseller and management-company hierarchy, if enabled commercially.
-   Subscription plans and entitlements.
-   Usage metering.
-   Billing and invoice integration.
-   Tenant domain and branding.
-   Dedicated deployment registration.
-   Platform audit logs.
-   Global notification provider configuration.
-   Support and operational diagnostics.

## 3.2 Customer administration

-   Company profile.
-   Branch/location management.
-   Buildings and floors.
-   Departments.
-   Employee directory.
-   Employee invitations and account lifecycle.
-   Role and permission assignment.
-   Reception desk setup.
-   Gate configuration.
-   Visitor categories.
-   Visit purposes.
-   Approval settings.
-   ID proof policy.
-   Visitor pass templates.
-   QR and pass validity policy.
-   Notification templates.
-   Data retention configuration.
-   Reports and audit history.

## 3.3 Visitor management

-   Online pre-registration.
-   Reception-created visitor.
-   Walk-in registration.
-   Visitor profile.
-   Contact verification.
-   Visitor photograph.
-   Identity document upload.
-   Identity document review.
-   Visitor categories.
-   Organization and vehicle details.
-   Visitor history.
-   Visitor block/watchlist.
-   Data retention and deletion workflow.

## 3.4 Booking and approval

-   Select company/location.
-   Select meeting employee.
-   Select visit date and time.
-   Purpose and notes.
-   Visitor details.
-   Accompanying visitors.
-   Submit booking.
-   Meeting-person notification.
-   Approve/reject.
-   Approval comments.
-   Cancellation.
-   Reschedule.
-   Expiry and no-show.
-   Approval reminder.
-   Employee delegation, as a later configurable feature.

## 3.5 Digital pass and ID card

-   Pass issuance after approval.
-   QR token creation.
-   QR revocation.
-   Pass validity.
-   Digital pass page.
-   PDF pass.
-   Badge template designer.
-   Company logo and branding.
-   Visitor photo.
-   Visitor name and ID.
-   Meeting person and department.
-   Date and validity.
-   Print support.
-   Reissue with old token revocation.

## 3.6 Reception and security operations

-   Reception dashboard.
-   QR scanner.
-   Booking lookup.
-   Visitor verification.
-   ID document review.
-   Check-in authorization.
-   Exit QR scanning.
-   Current-inside list.
-   Manual exception workflow.
-   Walk-in registration.
-   Badge printing.
-   Gate assignment.
-   Device registration.
-   Gate activity.
-   Emergency visitor list.
-   Delayed checkout alerts.

## 3.7 Employee application

-   Login and account recovery.
-   Push notification registration.
-   Pending visitor approvals.
-   Visitor request detail.
-   Approve/reject with reason.
-   Upcoming visitor list.
-   Current visitors.
-   Visit history.
-   Create invitation.
-   Employee profile.
-   Department and location information.
-   Emergency notification.
-   Deep links to booking details.

## 3.8 Security application

-   Secure login.
-   Device registration.
-   Assigned gate selection.
-   QR camera scanner.
-   Entry validation.
-   Exit validation.
-   Visitor photo and identity status.
-   Gate event history.
-   Current-inside visitor list.
-   Search booking.
-   Exception escalation.
-   Emergency evacuation list.
-   Device logout and revocation.

## 3.9 Visitor PWA

-   Public tenant booking page.
-   Mobile/email contact verification.
-   Visitor details.
-   Meeting person and location selection.
-   ID document upload.
-   Booking submission.
-   Booking status.
-   QR pass display.
-   Visit instructions.
-   Cancellation where allowed.
-   Reschedule request where allowed.
-   Privacy notice.
-   Installable PWA behaviour where supported.

------------------------------------------------------------------------

# 4. Tenant and Organization Architecture

Use a hierarchy that supports both small and large organizations without
hardcoding a particular enterprise structure.

``` text
Platform
  └── Tenant
       ├── Subscription / Entitlements
       ├── Tenant Settings
       └── Company
            ├── Departments
            ├── Employees
            └── Locations
                 ├── Buildings
                 │    └── Floors
                 ├── Reception Desks
                 └── Gates
```

A tenant may have one or more companies. A company may have multiple
locations. A location may contain multiple buildings and gates.

For small offices, the setup wizard should create one default company,
one location, one reception desk and one gate. The user should not need
to understand the full hierarchy.

## 4.1 Tenant isolation

Every tenant-owned business table must include `tenant_id`, directly or
through a rigorously enforced parent relationship. Prefer direct
`tenant_id` on high-value transactional tables for safer filtering and
indexing.

Requirements:

-   Tenant ID comes from authenticated server-side context, never
    trusted from request body.
-   Every repository query is tenant-scoped.
-   PostgreSQL Row-Level Security (RLS) provides defence in depth.
-   Set tenant context transaction-locally using `SET LOCAL`.
-   Use a non-owner application DB role without `BYPASSRLS`.
-   Background jobs must carry and validate tenant ID.
-   Object storage keys include tenant namespace.
-   Cache keys include tenant ID.
-   Search indexes include tenant scope.
-   Cross-tenant administrative operations use a separate privileged
    service path and are audited.
-   Automated tests must attempt cross-tenant reads and writes.

For dedicated deployments, use the same schema and code. Deployment
isolation is achieved by separate infrastructure, database, secrets and
storage, not a forked codebase.

------------------------------------------------------------------------

# 5. Identity, Authentication and User Lifecycle

## 5.1 Visitor identity

Visitor contact is **mobile number or email**.

A visitor may register with: - Mobile only. - Email only. - Both mobile
and email. - Reception-created identity with contact omitted only if
tenant policy allows it.

Verification rules: - Mobile: OTP. - Email: time-limited verification
link or OTP. - Do not assume a contact is verified merely because it was
entered. - Normalize mobile numbers to E.164 where possible. - Normalize
email case and whitespace. - Do not use contact details as the only
permanent identity key. - Avoid automatically merging two visitor
records solely because names match. - Duplicate detection may suggest a
match to authorized reception staff. - Store contact values encrypted
where appropriate and use keyed HMAC lookup values for exact matching.

Visitor profile data and visit data must remain separate.

## 5.2 Employee and operator authentication

-   Employee login by organization-provisioned account or verified
    email/mobile.
-   Admin, reception and security users require stronger authentication
    policies.
-   MFA should be mandatory for platform administrators and tenant
    administrators.
-   Support SSO/OIDC in a later enterprise phase.
-   Use short-lived access tokens and rotating refresh tokens.
-   Store refresh token hashes, not raw refresh tokens.
-   Revoke sessions on user suspension, password reset, role change or
    device revocation.
-   Apply session/device limits by role and tenant policy.

## 5.3 Mobile token storage

-   Store refresh credentials in iOS Keychain / Android Keystore-backed
    secure storage.
-   Never store secrets in AsyncStorage.
-   Use platform biometric unlock only as a convenience layer, not as
    server authentication.
-   Avoid logging tokens, OTPs or identity document URLs.
-   Use deep links with short-lived, single-purpose tokens.

------------------------------------------------------------------------

# 6. Visitor Booking and Approval Workflows

## 6.1 Online booking workflow

1.  Visitor opens tenant-specific booking URL.
2.  Visitor selects location and meeting person.
3.  Visitor enters name and mobile or email.
4.  Visitor verifies the chosen contact channel.
5.  Visitor enters visit date, time and purpose.
6.  Visitor uploads required ID proof.
7.  Visitor accepts the privacy notice and submits.
8.  Backend creates visitor/booking records.
9.  Booking status becomes `pending_approval`.
10. Meeting person receives push/in-app notification and configured
    email/SMS.
11. Meeting person approves or rejects.
12. On approval, booking becomes `approved`.
13. If required identity document has not yet been manually verified,
    pass issuance follows tenant policy. Recommended default: issue a
    pass marked `identity_verification_required`, but gate entry remains
    blocked until reception verifies the document.
14. Once policy requirements are satisfied, pass is issued or activated.
15. Visitor receives a secure pass link and QR code.
16. Reception/security scans QR at entry.
17. Backend validates the pass and gate.
18. Operator confirms identity and authorizes entry.
19. Entry event is committed atomically.
20. Visitor scans QR at exit.
21. Backend validates the active visit session and exit gate.
22. Exit event is committed and the visit session is closed.

## 6.2 Approval policy

Default: - Meeting person approves. - Rejection requires a reason. -
Approval is tied to a particular booking. - Approval does not grant
unlimited future access. - Approval changes, booking amendments and pass
reissue are audited. - If the meeting employee is inactive, the request
is routed to a configured tenant fallback queue; it must not silently
auto-approve. - No response results in expiry or escalation according to
tenant policy.

## 6.3 Booking state machine

Use explicit states and controlled transitions.

``` text
draft
  └── submitted
       └── pending_approval
            ├── rejected
            ├── cancelled
            ├── expired
            └── approved
                 ├── identity_verification_required
                 ├── pass_ready
                 └── pass_issued
                      ├── checked_in
                      │    └── checked_out
                      ├── expired
                      ├── revoked
                      └── no_show
```

Avoid one giant status field for every independent concern. Store
booking lifecycle, identity review state, pass state and visit session
state separately. Derive the user-facing state from these dimensions.

## 6.4 ID proof review workflow

1.  Visitor uploads a document.
2.  File is placed in quarantine.
3.  File type, signature, size and malware checks run.
4.  Clean file moves to private encrypted storage.
5.  Authorized reception user opens the document through a short-lived
    authorized download URL.
6.  Reception marks it `verified` or `rejected`.
7.  Rejection requires a reason and may request re-upload.
8.  Reviewer identity, time, document version and decision are recorded.
9.  Only authorized roles can view the document.
10. Retention policy controls deletion.

Do not require the meeting employee to see the full ID document by
default.

## 6.5 Walk-in workflow

1.  Reception creates a booking.
2.  Captures visitor details and contact if available.
3.  Captures visitor photo where policy requires it.
4.  Uploads identity document.
5.  Selects meeting person.
6.  Sends approval request.
7.  Meeting person approves.
8.  Reception verifies identity proof.
9.  Pass is activated.
10. Security authorizes entry.

Any emergency override must require an authorized role, reason,
additional confirmation and immutable audit event. Overrides must never
silently bypass policy.

------------------------------------------------------------------------

# 7. QR Pass and Gate Authorization Design

## 7.1 QR payload

Never place visitor name, phone, email, ID number or other personal data
in the QR code.

Use a cryptographically random opaque token with at least 128 bits of
entropy; 256 bits is preferred. The QR may contain a URL with the token,
but the token must not reveal business data.

Example shape:

``` text
https://visitor.example.com/p/<opaque-random-token>
```

Database stores a hash of the token, not the raw token. The raw token is
delivered once to the visitor and is not recoverable from the database.

## 7.2 Validation checks

On scan, validate:

-   Token exists and hash matches.
-   Token is not revoked.
-   Pass belongs to the current tenant.
-   Booking is approved.
-   Required ID verification is complete.
-   Current time is within pass validity and allowed grace period.
-   Current gate is permitted.
-   Visitor is not blocked.
-   Booking has not been cancelled.
-   Pass has not already been used for entry.
-   No active visit session exists for this booking.
-   Exit scan has an active visit session.
-   Device is registered, active and authorized for the gate.
-   Operator has required permission.

Return a safe decision code and minimal display data. Do not return the
ID document itself as part of scan validation.

## 7.3 Entry and exit

Entry: - Scan. - Show visitor details and photo. - Show identity
verification state. - Operator visually checks identity. - Operator
explicitly confirms. - Backend creates `check_in` event and visit
session in one transaction. - Use idempotency key to prevent duplicate
entry.

Exit: - Scan same pass or an exit-specific signed credential. - Confirm
active visit session. - Confirm gate supports exit. - Commit `check_out`
event and close session atomically. - Duplicate exit scans return a safe
`already_checked_out` response. - If exit QR scan is unavailable, only
an authorized manual exception can close the session, with reason and
audit.

## 7.4 QR replay and screenshots

A screenshot of a QR code may be copied. QR secrecy alone is not a
complete access-control system.

Mitigations: - One active visit session per booking. - One-time entry
transition. - Server-side state validation. - Gate/device
authentication. - Short validity window. - Revocation. - Optional
visitor OTP or receptionist identity check for high-risk categories. -
Alert on simultaneous scans at different gates. - Rate limiting. -
Atomic database transitions. - Device and operator audit.

------------------------------------------------------------------------

# 8. Functional RBAC Matrix

Implement permissions as granular strings, not hardcoded role checks
scattered through handlers.

Example permission namespace:

``` text
tenant.read
tenant.update
employee.read
employee.create
employee.update
employee.suspend
visitor.read
visitor.create
visitor.document.read
visitor.document.review
booking.create
booking.read
booking.approve.own
booking.reject.own
booking.cancel
pass.issue
pass.revoke
gate.scan
gate.entry.authorize
gate.exit.authorize
visitor.manual_checkout
report.read
report.export
audit.read
role.manage
device.manage
billing.manage
```

## 8.1 Role matrix

  ------------------------------------------------------------------------------------------------------
  Capability            Tenant Admin   HR Admin      Reception        Security     Employee      Auditor
  ---------------- ----------------- ---------- -------------- --------------- ------------ ------------
  Company settings              Full         No             No              No           No         Read

  Employee                      Full       Full             No              No  Own profile         Read
  management                                                                                

  Visitor                       Full    Limited           Full         Limited   Invitation         Read
  registration                                                                              

  View visitor                  Full    Limited           Full     Gate-scoped Own requests         Read
  details                                                                                   

  View ID document   Full/configured      No by       Assigned   No by default           No   Restricted
                                        default         review                              

  Verify ID proof               Full         No           Full              No           No         Read

  Create booking                Full    Limited           Full              No          Yes           No

  Approve booking     Admin override         No  No by default              No Own requests           No
                                only                                                        

  Issue/revoke                  Full         No   Policy-based              No           No           No
  pass                                                                                      

  Scan QR                   Optional         No            Yes             Yes           No           No

  Authorize entry           Optional         No            Yes             Yes           No           No

  Authorize exit            Optional         No            Yes             Yes           No           No

  View                          Full    Limited           Full   Gate/location      Limited         Read
  current-inside                                                        scoped              

  Reports                       Full   HR scope      Reception      Gate scope  Own history         Read
                                                         scope                              

  Audit logs                    Full    Limited    Own actions     Own actions           No         Read

  Manage devices                Full         No             No Supervisor only           No         Read

  Manage roles                  Full         No             No              No           No           No
  ------------------------------------------------------------------------------------------------------

This matrix is a starting point. Effective authorization must also
consider tenant, company, location, department, assigned gate and
resource ownership.

## 8.2 Important authorization rules

-   An employee can approve only bookings where they are the meeting
    person, unless a specifically authorized delegated approval is
    configured.
-   Reception can review ID documents only for assigned locations or
    bookings.
-   Security can scan only at assigned gates.
-   Security does not automatically get permission to download identity
    documents.
-   Auditors have read-only access and cannot change operational
    records.
-   Tenant administrators cannot access another tenant.
-   Platform support access must be time-bound, explicitly authorized
    and audited.
-   Role changes invalidate or refresh affected authorization sessions.

------------------------------------------------------------------------

# 9. PostgreSQL Database Design

Use PostgreSQL 16+ as the initial baseline, with version selection
confirmed against the chosen hosting environment.

## 9.1 Database conventions

-   UUID primary keys.
-   `tenant_id` on tenant-owned tables.
-   `timestamptz` for all timestamps.
-   Store UTC; render in tenant/location timezone.
-   Use `numeric` for money.
-   Use enums sparingly; lookup tables or constrained text values are
    easier to evolve for business states.
-   Use `jsonb` only for extensible configuration, provider payloads and
    metadata---not as a replacement for relational design.
-   Foreign keys for referential integrity.
-   Composite unique constraints including tenant scope.
-   Soft deletion only where business semantics require it.
-   Immutable event tables for gate events and audit logs.
-   Index every common tenant-scoped query.
-   Add partial indexes for active/pending records.
-   Never store raw OTPs, raw QR tokens or raw refresh tokens.
-   Avoid storing full identity numbers unless legally necessary.

## 9.2 Core table inventory

### Platform and tenant

-   `platform_users`
-   `resellers`
-   `tenants`
-   `tenant_settings`
-   `tenant_domains`
-   `subscription_plans`
-   `subscriptions`
-   `subscription_entitlements`
-   `usage_counters`
-   `billing_customers`
-   `billing_invoices`

### Organization

-   `companies`
-   `locations`
-   `buildings`
-   `floors`
-   `departments`
-   `employees`
-   `employee_location_assignments`

### Identity and access

-   `users`
-   `user_identities`
-   `user_sessions`
-   `refresh_tokens`
-   `mfa_factors`
-   `roles`
-   `permissions`
-   `role_permissions`
-   `user_roles`
-   `role_scopes`
-   `registered_devices`

### Visitor

-   `visitors`
-   `visitor_contacts`
-   `visitor_photos`
-   `visitor_documents`
-   `visitor_document_reviews`
-   `visitor_organizations`
-   `visitor_vehicles`
-   `visitor_categories`
-   `visitor_restrictions`

### Booking and approval

-   `visitor_bookings`
-   `booking_visitors`
-   `booking_approvals`
-   `booking_status_history`
-   `booking_attachments`
-   `booking_reschedule_requests`

### Pass

-   `visitor_passes`
-   `pass_templates`
-   `pass_template_versions`
-   `pass_issuance_history`

### Physical access

-   `gates`
-   `reception_desks`
-   `gate_devices`
-   `gate_device_assignments`
-   `visit_sessions`
-   `gate_events`
-   `gate_event_reviews`
-   `access_policies`
-   `access_policy_rules`

### Platform services

-   `notification_templates`
-   `notifications`
-   `notification_deliveries`
-   `webhook_endpoints`
-   `webhook_deliveries`
-   `audit_logs`
-   `data_retention_jobs`
-   `consent_records`
-   `privacy_requests`
-   `outbox_events`
-   `idempotency_keys`

## 9.3 Relationship model

``` mermaid
erDiagram
    TENANTS ||--o{ COMPANIES : owns
    TENANTS ||--o{ USERS : contains
    COMPANIES ||--o{ LOCATIONS : operates
    COMPANIES ||--o{ EMPLOYEES : employs
    LOCATIONS ||--o{ GATES : contains
    LOCATIONS ||--o{ BUILDINGS : contains
    VISITORS ||--o{ VISITOR_CONTACTS : has
    VISITORS ||--o{ VISITOR_DOCUMENTS : uploads
    VISITORS ||--o{ VISITOR_BOOKINGS : requests
    EMPLOYEES ||--o{ VISITOR_BOOKINGS : hosts
    VISITOR_BOOKINGS ||--o{ BOOKING_APPROVALS : has
    VISITOR_BOOKINGS ||--o| VISITOR_PASSES : issues
    VISITOR_PASSES ||--o{ VISIT_SESSIONS : authorizes
    VISIT_SESSIONS ||--o{ GATE_EVENTS : records
    GATES ||--o{ GATE_EVENTS : receives
    USERS ||--o{ AUDIT_LOGS : generates
```

## 9.4 Reference SQL schema

The following is a foundational migration specification. Claude Code
must expand it into complete ordered migrations with constraints,
indexes, RLS policies and tests. Do not treat this excerpt as the entire
production schema.

``` sql
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active'
      CHECK (status IN ('provisioning','active','suspended','closed')),
    deployment_mode TEXT NOT NULL DEFAULT 'saas'
      CHECK (deployment_mode IN ('saas','dedicated')),
    timezone TEXT NOT NULL DEFAULT 'Asia/Kolkata',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE companies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    name TEXT NOT NULL,
    legal_name TEXT,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);

CREATE TABLE locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    company_id UUID NOT NULL,
    name TEXT NOT NULL,
    code TEXT,
    timezone TEXT NOT NULL DEFAULT 'Asia/Kolkata',
    address JSONB,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, company_id)
      REFERENCES companies(tenant_id, id)
);

CREATE TABLE departments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    company_id UUID NOT NULL,
    name TEXT NOT NULL,
    code TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, company_id)
      REFERENCES companies(tenant_id, id)
);

CREATE TABLE employees (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    company_id UUID NOT NULL,
    department_id UUID,
    employee_code TEXT,
    full_name TEXT NOT NULL,
    designation TEXT,
    work_email TEXT,
    work_mobile TEXT,
    status TEXT NOT NULL DEFAULT 'active'
      CHECK (status IN ('active','inactive','suspended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, company_id)
      REFERENCES companies(tenant_id, id),
    FOREIGN KEY (tenant_id, department_id)
      REFERENCES departments(tenant_id, id)
);

CREATE TABLE visitors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    full_name TEXT NOT NULL,
    organization_name TEXT,
    status TEXT NOT NULL DEFAULT 'active'
      CHECK (status IN ('active','blocked','archived')),
    photo_object_key TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);

CREATE TABLE visitor_contacts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    visitor_id UUID NOT NULL,
    contact_type TEXT NOT NULL CHECK (contact_type IN ('mobile','email')),
    encrypted_value BYTEA NOT NULL,
    lookup_hmac BYTEA NOT NULL,
    verified_at TIMESTAMPTZ,
    is_primary BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, visitor_id)
      REFERENCES visitors(tenant_id, id)
);

CREATE INDEX visitor_contacts_lookup_idx
ON visitor_contacts(tenant_id, contact_type, lookup_hmac);

CREATE TABLE visitor_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    name TEXT NOT NULL,
    requires_document BOOLEAN NOT NULL DEFAULT true,
    requires_photo BOOLEAN NOT NULL DEFAULT false,
    default_validity_minutes INTEGER NOT NULL DEFAULT 480
      CHECK (default_validity_minutes BETWEEN 1 AND 10080),
    is_active BOOLEAN NOT NULL DEFAULT true,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, name)
);

CREATE TABLE visitor_bookings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    visitor_id UUID NOT NULL,
    employee_id UUID NOT NULL,
    location_id UUID NOT NULL,
    category_id UUID,
    purpose TEXT NOT NULL,
    scheduled_start TIMESTAMPTZ NOT NULL,
    scheduled_end TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'pending_approval'
      CHECK (status IN (
        'draft','pending_approval','approved','rejected',
        'cancelled','expired','no_show','completed'
      )),
    submitted_at TIMESTAMPTZ,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, visitor_id)
      REFERENCES visitors(tenant_id, id),
    FOREIGN KEY (tenant_id, employee_id)
      REFERENCES employees(tenant_id, id),
    FOREIGN KEY (tenant_id, location_id)
      REFERENCES locations(tenant_id, id),
    FOREIGN KEY (tenant_id, category_id)
      REFERENCES visitor_categories(tenant_id, id),
    CHECK (scheduled_end IS NULL OR scheduled_end > scheduled_start)
);

CREATE INDEX bookings_host_schedule_idx
ON visitor_bookings(tenant_id, employee_id, scheduled_start DESC);

CREATE INDEX bookings_pending_idx
ON visitor_bookings(tenant_id, scheduled_start)
WHERE status = 'pending_approval';

CREATE TABLE booking_approvals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    booking_id UUID NOT NULL,
    approver_employee_id UUID NOT NULL,
    decision TEXT NOT NULL
      CHECK (decision IN ('pending','approved','rejected')),
    comment TEXT,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, booking_id)
      REFERENCES visitor_bookings(tenant_id, id),
    FOREIGN KEY (tenant_id, approver_employee_id)
      REFERENCES employees(tenant_id, id)
);

CREATE TABLE visitor_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    visitor_id UUID NOT NULL,
    document_type TEXT NOT NULL,
    object_key TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    file_size_bytes BIGINT NOT NULL CHECK (file_size_bytes > 0),
    checksum_sha256 BYTEA NOT NULL,
    scan_status TEXT NOT NULL DEFAULT 'quarantined'
      CHECK (scan_status IN ('quarantined','clean','infected','failed')),
    review_status TEXT NOT NULL DEFAULT 'pending'
      CHECK (review_status IN ('pending','verified','rejected')),
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    retention_until TIMESTAMPTZ,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, visitor_id)
      REFERENCES visitors(tenant_id, id)
);

CREATE TABLE visitor_passes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    booking_id UUID NOT NULL,
    token_hash BYTEA NOT NULL,
    status TEXT NOT NULL DEFAULT 'active'
      CHECK (status IN ('active','revoked','expired','consumed')),
    valid_from TIMESTAMPTZ NOT NULL,
    valid_until TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ,
    UNIQUE (tenant_id, id),
    UNIQUE (token_hash),
    FOREIGN KEY (tenant_id, booking_id)
      REFERENCES visitor_bookings(tenant_id, id),
    CHECK (valid_until > valid_from)
);

CREATE TABLE gates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    location_id UUID NOT NULL,
    name TEXT NOT NULL,
    gate_type TEXT NOT NULL CHECK (gate_type IN ('entry','exit','both')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, location_id)
      REFERENCES locations(tenant_id, id)
);

CREATE TABLE visit_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    booking_id UUID NOT NULL,
    pass_id UUID NOT NULL,
    visitor_id UUID NOT NULL,
    status TEXT NOT NULL DEFAULT 'inside'
      CHECK (status IN ('inside','checked_out','exception_closed')),
    checked_in_at TIMESTAMPTZ NOT NULL,
    checked_in_gate_id UUID NOT NULL,
    checked_out_at TIMESTAMPTZ,
    checked_out_gate_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, booking_id)
      REFERENCES visitor_bookings(tenant_id, id),
    FOREIGN KEY (tenant_id, pass_id)
      REFERENCES visitor_passes(tenant_id, id),
    FOREIGN KEY (tenant_id, visitor_id)
      REFERENCES visitors(tenant_id, id),
    FOREIGN KEY (tenant_id, checked_in_gate_id)
      REFERENCES gates(tenant_id, id),
    FOREIGN KEY (tenant_id, checked_out_gate_id)
      REFERENCES gates(tenant_id, id)
);

CREATE UNIQUE INDEX one_open_visit_per_booking
ON visit_sessions(tenant_id, booking_id)
WHERE status = 'inside';

CREATE TABLE gate_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    visit_session_id UUID,
    booking_id UUID NOT NULL,
    pass_id UUID NOT NULL,
    gate_id UUID NOT NULL,
    operator_user_id UUID NOT NULL,
    event_type TEXT NOT NULL
      CHECK (event_type IN ('entry','exit','denied','manual_exception')),
    decision_code TEXT NOT NULL,
    device_id UUID,
    idempotency_key TEXT,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, gate_id)
      REFERENCES gates(tenant_id, id)
);

CREATE UNIQUE INDEX gate_event_idempotency_idx
ON gate_events(tenant_id, idempotency_key)
WHERE idempotency_key IS NOT NULL;

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    actor_user_id UUID,
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id UUID,
    request_id TEXT,
    ip_address INET,
    user_agent TEXT,
    before_data JSONB,
    after_data JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX audit_logs_resource_idx
ON audit_logs(tenant_id, resource_type, resource_id, created_at DESC);
```

## 9.5 Required additional database work

Claude Code must add: - `users`, `user_identities`, sessions and refresh
tokens. - Roles, permissions, role-permission mapping and scoped
user-role mapping. - Company, building and floor hierarchy. - Reception
desks and gate devices. - Booking visitor join table for accompanying
visitors. - Document review history. - Pass templates and versioning. -
Booking status history. - Notifications and delivery attempts. - Outbox
and idempotency tables. - Subscription and entitlements. - Consent and
privacy request records. - Visitor restriction/watchlist tables. - RLS
policies for every tenant-owned table. - Trigger/function or
application-level controls preventing invalid transitions. -
`updated_at` management. - Data retention and deletion support.

Do not implement a database migration by copying the reference SQL
blindly. Review and test every foreign key, uniqueness rule and RLS
policy.

------------------------------------------------------------------------

# 10. Go Backend Architecture

## 10.1 Project layout

``` text
backend/
├── cmd/
│   ├── api/
│   │   └── main.go
│   ├── worker/
│   │   └── main.go
│   └── migrate/
├── internal/
│   ├── platform/
│   ├── tenant/
│   ├── organization/
│   ├── employee/
│   ├── identity/
│   ├── auth/
│   ├── rbac/
│   ├── visitor/
│   ├── document/
│   ├── booking/
│   ├── approval/
│   ├── pass/
│   ├── gate/
│   ├── access/
│   ├── device/
│   ├── notification/
│   ├── reporting/
│   ├── audit/
│   ├── billing/
│   ├── retention/
│   ├── storage/
│   ├── outbox/
│   └── shared/
├── migrations/
├── api/
│   └── openapi.yaml
├── configs/
├── scripts/
├── deployments/
├── tests/
├── Dockerfile
├── Makefile
└── go.mod
```

## 10.2 Backend principles

-   Use Go with a maintained router such as Chi or Gin. Select one and
    use it consistently.
-   Use `pgx` and `sqlc` for explicit, typed database access.
-   Use service/repository boundaries without excessive abstraction.
-   Use constructor-based dependency injection.
-   Use context cancellation and timeouts.
-   Use structured logging.
-   Validate request DTOs at the boundary.
-   Keep HTTP handlers thin.
-   Business rules belong in services/domain packages.
-   Use database transactions for approval, pass issuance, entry and
    exit transitions.
-   Use the transactional outbox for reliable notifications.
-   Use background workers for email, SMS, push, document scanning and
    retention.
-   Use OpenAPI as the contract.
-   Do not let mobile or web clients access PostgreSQL directly.

## 10.3 Suggested domain services

-   `TenantService`
-   `OrganizationService`
-   `EmployeeService`
-   `IdentityService`
-   `AuthService`
-   `VisitorService`
-   `VisitorDocumentService`
-   `BookingService`
-   `ApprovalService`
-   `PassService`
-   `GateAuthorizationService`
-   `VisitSessionService`
-   `DeviceService`
-   `NotificationService`
-   `AuditService`
-   `ReportService`
-   `SubscriptionService`
-   `RetentionService`

## 10.4 Transaction-critical operations

### Approve booking

-   Lock booking row.
-   Validate tenant.
-   Validate booking state.
-   Validate approver is the meeting person.
-   Validate employee is active.
-   Insert approval decision.
-   Update booking state.
-   Add status history.
-   Add audit event.
-   Insert outbox notification.
-   Commit.

### Issue pass

-   Lock booking.
-   Validate approved status.
-   Validate pass policy.
-   Validate required identity review.
-   Generate secure random token.
-   Hash token.
-   Insert pass record.
-   Store no raw token.
-   Insert audit and outbox events.
-   Commit.
-   Return raw token only to the issuance flow for secure delivery.

### Entry

-   Lock pass and booking/session records.
-   Validate pass, booking, tenant, gate, device and operator.
-   Validate ID review and visitor restrictions.
-   Check no open visit exists.
-   Insert visit session.
-   Insert gate event.
-   Add audit event.
-   Commit atomically.

### Exit

-   Lock active visit session.
-   Validate pass and exit gate.
-   Ensure session is still open.
-   Update session.
-   Insert exit gate event.
-   Add audit event.
-   Commit atomically.

## 10.5 Error model

Use stable API error codes, for example:

``` json
{
  "error": {
    "code": "PASS_ALREADY_USED",
    "message": "This pass has already been used for entry.",
    "request_id": "req_..."
  }
}
```

Do not leak database errors, stack traces, internal object keys, token
hashes or security policy details to clients.

------------------------------------------------------------------------

# 11. REST API Specification

Base URL:

``` text
/api/v1
```

All authenticated endpoints use bearer access tokens, tenant context
derived from authentication and server-side authorization. Public
visitor endpoints use short-lived purpose-specific verification
credentials and strict rate limits.

## 11.1 Authentication

  Method   Endpoint                    Purpose
  -------- --------------------------- ---------------------------------
  POST     `/auth/visitor/challenge`   Start mobile/email verification
  POST     `/auth/visitor/verify`      Verify OTP or email challenge
  POST     `/auth/login`               Employee/operator login
  POST     `/auth/refresh`             Rotate refresh token
  POST     `/auth/logout`              Revoke current session
  POST     `/auth/mfa/challenge`       Start MFA
  POST     `/auth/mfa/verify`          Verify MFA
  GET      `/auth/me`                  Current user profile

## 11.2 Public visitor booking

  ------------------------------------------------------------------------------------------
  Method                  Endpoint                                   Purpose
  ----------------------- ------------------------------------------ -----------------------
  GET                     `/public/{tenantSlug}/config`              Public booking
                                                                     configuration

  GET                     `/public/{tenantSlug}/locations`           Available locations

  GET                     `/public/{tenantSlug}/employees`           Search meeting persons

  POST                    `/public/{tenantSlug}/visitor-challenge`   Verify contact

  POST                    `/public/{tenantSlug}/documents/presign`   Upload authorization

  POST                    `/public/{tenantSlug}/bookings`            Submit booking

  GET                     `/public/bookings/{publicToken}`           Booking status

  POST                    `/public/bookings/{publicToken}/cancel`    Request cancellation

  GET                     `/public/passes/{passToken}`               Display pass
  ------------------------------------------------------------------------------------------

Public endpoints must not reveal employee private contact details or
visitor records.

## 11.3 Employee

  -----------------------------------------------------------------------------------
  Method                  Endpoint                            Purpose
  ----------------------- ----------------------------------- -----------------------
  GET                     `/employee/me`                      Employee profile

  GET                     `/employee/bookings`                My visitor bookings

  GET                     `/employee/bookings/pending`        Pending approvals

  GET                     `/employee/bookings/{id}`           Booking details

  POST                    `/employee/bookings/{id}/approve`   Approve

  POST                    `/employee/bookings/{id}/reject`    Reject

  POST                    `/employee/invitations`             Create invitation

  GET                     `/employee/visitors/upcoming`       Upcoming visitors

  GET                     `/employee/visitors/inside`         Current visitors hosted
                                                              by employee
  -----------------------------------------------------------------------------------

## 11.4 Reception

  Method   Endpoint                             Purpose
  -------- ------------------------------------ ---------------------------
  GET      `/reception/dashboard`               Reception dashboard
  POST     `/reception/walk-ins`                Create walk-in booking
  GET      `/reception/bookings`                Search bookings
  GET      `/reception/bookings/{id}`           Booking details
  GET      `/reception/documents/pending`       Documents awaiting review
  POST     `/reception/documents/{id}/verify`   Verify ID proof
  POST     `/reception/documents/{id}/reject`   Reject ID proof
  POST     `/reception/passes/{id}/issue`       Issue/reissue pass
  GET      `/reception/visitors/inside`         Visitors currently inside
  GET      `/reception/reports/daily`           Daily register

## 11.5 Gate and security

  Method   Endpoint                      Purpose
  -------- ----------------------------- -----------------------
  POST     `/gate/scan/validate`         Validate scanned pass
  POST     `/gate/entry/authorize`       Authorize entry
  POST     `/gate/exit/authorize`        Authorize exit
  GET      `/gate/current-inside`        Visitors inside
  GET      `/gate/events`                Gate event history
  POST     `/gate/manual-exception`      Authorized exception
  GET      `/gate/emergency-register`    Evacuation register
  POST     `/gate/devices/register`      Register device
  POST     `/gate/devices/{id}/revoke`   Revoke device

## 11.6 Administration

  Method     Endpoint                      Purpose
  ---------- ----------------------------- -----------------------
  GET/POST   `/admin/companies`            Company management
  GET/POST   `/admin/locations`            Location management
  GET/POST   `/admin/buildings`            Building management
  GET/POST   `/admin/departments`          Department management
  GET/POST   `/admin/employees`            Employee management
  GET/POST   `/admin/gates`                Gate management
  GET/POST   `/admin/reception-desks`      Desk management
  GET/POST   `/admin/visitor-categories`   Category management
  GET/POST   `/admin/pass-templates`       Template management
  GET/POST   `/admin/access-policies`      Policy management
  GET/POST   `/admin/roles`                Role management
  GET        `/admin/audit-logs`           Audit search
  GET        `/admin/reports/*`            Reporting

## 11.7 API request examples

### Create booking

``` json
{
  "location_id": "uuid",
  "meeting_employee_id": "uuid",
  "visitor": {
    "full_name": "Example Visitor",
    "contact": {
      "type": "mobile",
      "value": "+919876543210",
      "verification_token": "short-lived-verification-token"
    },
    "organization_name": "Example Company"
  },
  "purpose": "Project discussion",
  "scheduled_start": "2026-12-28T10:30:00+05:30",
  "scheduled_end": "2026-12-28T11:30:00+05:30",
  "category_id": "uuid",
  "document_ids": ["uuid"]
}
```

The server must validate that the verification token is valid,
unexpired, single-use and associated with the submitted contact. Do not
trust a client-provided `verified: true` field.

### Approve booking

``` json
{
  "comment": "Approved for project discussion."
}
```

### Validate QR

``` json
{
  "qr_token": "opaque-token",
  "gate_id": "uuid",
  "device_id": "uuid",
  "direction": "entry",
  "idempotency_key": "client-generated-unique-value"
}
```

### Validation response

``` json
{
  "decision": "requires_operator_confirmation",
  "reason_code": "PASS_VALID",
  "booking_id": "uuid",
  "visitor": {
    "display_name": "Example Visitor",
    "photo_available": true
  },
  "meeting_person": {
    "display_name": "Example Employee",
    "department": "Operations"
  },
  "identity_review": "verified",
  "valid_from": "2026-12-28T10:00:00Z",
  "valid_until": "2026-12-28T12:00:00Z"
}
```

This is a preview, not an authorization. A separate explicit authorize
call must perform the atomic state transition.

## 11.8 API standards

-   JSON request and response.
-   UTC timestamps in storage and ISO 8601 in API.
-   Cursor pagination for high-volume events.
-   Request IDs and trace IDs.
-   Idempotency keys on state-changing operations.
-   Consistent error envelope.
-   API versioning.
-   OpenAPI specification and generated client types.
-   Rate limits by tenant, IP, user, device and endpoint.
-   Strict request body limits.
-   File uploads through presigned URLs with server-side completion
    verification.
-   No secrets in URLs except purpose-specific, short-lived visitor
    tokens.
-   Audit sensitive actions.

------------------------------------------------------------------------

# 12. Next.js Frontend Architecture

## 12.1 Applications

Use a monorepo with separate Next.js applications or a clearly separated
application structure:

``` text
apps/
├── admin-web/
├── reception-web/
└── visitor-pwa/
```

A shared component library and API client should be used.

## 12.2 Admin portal navigation

``` text
Dashboard
Organization
  - Companies
  - Locations
  - Buildings
  - Floors
  - Departments
Employees
  - Employee Directory
  - Invitations
Visitors
  - Visitor Directory
  - Documents
  - Restricted Visitors
Bookings
  - All Bookings
  - Pending
  - Approved
  - Rejected
Gate Operations
  - Gates
  - Devices
  - Current Visitors
Pass Management
  - Pass Templates
  - Issued Passes
Reports
  - Visitor Register
  - Entry/Exit
  - Employee-wise
  - Gate-wise
  - Exceptions
Settings
  - Approval
  - ID Verification
  - Notifications
  - Retention
  - Roles and Permissions
Billing
Audit Logs
```

## 12.3 Reception interface

Prioritize operational speed: - Large QR scan action. -
Keyboard-friendly search. - Search by visitor name, contact, booking ID
or pass ID. - Minimal clicks for verification. - Clear warning and
success states. - Visitor photo and host details. - Document review
panel. - Current-inside panel. - Fast walk-in registration. - Badge
print action. - Screen designed for 1366px desktop and tablet layouts.

## 12.4 Visitor PWA

-   Public tenant branding.
-   Responsive mobile-first forms.
-   Accessible form controls.
-   Contact verification.
-   Upload progress.
-   Clear booking status.
-   QR display with brightness-friendly view.
-   No sensitive document exposure.
-   Service worker only for safe static assets and non-sensitive shell
    content.
-   Do not cache visitor ID documents or privileged API responses in
    service-worker caches.
-   Clear local visitor state after logout/expiry.
-   Support deep links from SMS/email.

## 12.5 Frontend technical conventions

-   TypeScript strict mode.
-   Next.js App Router.
-   Server Components for safe server-rendered content.
-   Client Components only where interaction requires them.
-   TanStack Query or an equivalent server-state library.
-   React Hook Form + Zod.
-   Shared typed API client generated from OpenAPI.
-   Centralized error handling.
-   Permission-aware navigation, with backend authorization remaining
    authoritative.
-   Avoid putting secrets in `NEXT_PUBLIC_*`.
-   CSP and secure headers.
-   No direct database access from browser.
-   Do not put long-lived tokens in localStorage.

------------------------------------------------------------------------

# 13. Expo Mobile Applications

## 13.1 Monorepo structure

``` text
apps/
├── employee-mobile/
└── security-mobile/

packages/
├── mobile-ui/
├── api-client/
├── auth/
├── schemas/
├── design-tokens/
└── mobile-utils/
```

Both apps can share authentication, networking, design tokens, push
notification registration and UI components. Do not merge their
permission models or operational navigation.

## 13.2 Employee application screens

``` text
Authentication
Dashboard
Pending Approvals
Booking Details
Approve / Reject
Upcoming Visitors
Current Visitors
Visit History
Create Invitation
Notifications
Profile
Settings
```

Push notifications: - New booking approval request. - Visitor arrival
notification. - Visitor checked in. - Visitor checked out. - Booking
cancelled. - Emergency alert.

Push payload should contain identifiers and safe text only, not identity
documents or unnecessary personal information.

## 13.3 Security application screens

``` text
Authentication
Device Registration
Gate Selection
QR Scanner
Scan Result
Identity Check
Authorize Entry
Authorize Exit
Current Inside
Gate Event History
Emergency Register
Exception Request
Profile / Logout
```

Security application requirements: - Camera permission handling. -
Flashlight. - QR scanning. - Device registration. - Gate assignment. -
Device revocation. - Network status. - Clear distinction between
validation and authorization. - Prevent repeated submission. -
Idempotency keys. - No local storage of raw QR tokens beyond the minimum
processing window. - App lock and session timeout. - Optional
managed-device controls for enterprise.

## 13.4 Mobile release

-   Expo development builds for production capabilities.
-   EAS Build and EAS Submit where appropriate.
-   Separate development, staging and production configurations.
-   Android internal testing.
-   iOS TestFlight.
-   Secure environment configuration.
-   Push credentials managed securely.
-   Crash reporting with PII redaction.
-   App version enforcement for security-critical releases.

------------------------------------------------------------------------

# 14. File Storage and Document Security

Use an S3-compatible storage interface. Support AWS S3, MinIO and other
compatible providers.

Object key structure:

``` text
tenant/{tenant_id}/visitor-documents/{document_id}/{version}
tenant/{tenant_id}/visitor-photos/{visitor_id}/{version}
tenant/{tenant_id}/passes/{pass_id}/{version}
tenant/{tenant_id}/exports/{export_id}
```

Rules: - Private bucket only. - Server-generated object keys. -
Presigned upload with short expiry. - Upload completion verification. -
File size limits. - MIME and magic-byte validation. - Malware
scanning. - Quarantine before approval. - Encryption at rest. - TLS in
transit. - No public object URLs. - Short-lived presigned download
URLs. - Audit every document access. - Retention and deletion
lifecycle. - Prevent path traversal and arbitrary object-key
injection. - Ensure tenant scope before generating any signed URL.

For ID documents, consider field-level encryption for sensitive
extracted metadata. Avoid extracting or storing ID numbers unless a
clear use case and lawful basis exist.

------------------------------------------------------------------------

# 15. Notification Architecture

Provider adapters: - SMS provider. - Email provider. - Expo push
notifications. - Optional WhatsApp Business provider in a later phase.

Notification events: - Booking submitted. - Approval requested. -
Booking approved/rejected. - Pass issued. - Pass revoked. - Visit
reminder. - Visitor arrived. - Entry recorded. - Exit recorded. -
Delayed checkout. - Emergency alert.

Use a transactional outbox: 1. Business transaction writes the outbox
event. 2. Worker claims pending event. 3. Provider adapter sends
notification. 4. Delivery attempt is recorded. 5. Retry with bounded
exponential backoff. 6. Dead-letter or failed state after retry limit.
7. Idempotent delivery where provider supports it.

Do not make booking approval dependent on synchronous SMS/email
delivery.

------------------------------------------------------------------------

# 16. Offline and Network Failure Strategy

The first release is online-first. Do not promise fully offline access
authorization without a deliberate security design.

When the network is unavailable: - Show a clear offline state. - Do not
treat a cached QR result as current authorization. - Do not permit
ordinary entry based solely on stale cached data. - Allow a controlled
emergency paper/manual process defined by tenant policy. - Queue
non-security-critical telemetry where appropriate. - Record manual
exception details when connectivity returns. - Never silently create an
entry event without authoritative validation.

A future offline mode may use signed, short-lived, gate-bound validation
data, secure device storage, clock-drift checks, revocation limitations
and reconciliation. It must undergo a separate threat model and security
review.

------------------------------------------------------------------------

# 17. Security Architecture

## 17.1 Threat model

Threats to address: - Cross-tenant data leakage. - Stolen visitor QR. -
QR replay. - Fake or modified QR. - Compromised reception account. -
Compromised security phone. - Malicious identity document upload. -
Publicly exposed object storage. - Unauthorized ID document viewing. -
Employee approval spoofing. - Session theft. - OTP abuse. - Enumeration
of visitor and employee records. - Privilege escalation. - Duplicate
entry/exit race conditions. - Malicious support access. - Data retention
failure.

## 17.2 Required controls

### Authentication

-   Strong password policy or federated login.
-   MFA for privileged accounts.
-   OTP rate limiting.
-   Refresh token rotation.
-   Session revocation.
-   Secure mobile token storage.

### Authorization

-   RBAC and resource scope.
-   Tenant enforcement.
-   Location and gate scope.
-   Backend checks on every sensitive endpoint.
-   RLS defence in depth.

### Application

-   Input validation.
-   Output encoding.
-   CSRF protection where cookie auth is used.
-   CORS allowlist.
-   CSP.
-   SSRF prevention.
-   SQL injection prevention through parameterized queries.
-   Request size limits.
-   Rate limiting.
-   Dependency scanning.
-   Secret scanning.

### Data

-   TLS.
-   Encrypted backups.
-   Encrypted object storage.
-   Field-level encryption where justified.
-   HMAC lookup indexes.
-   Data retention and deletion.
-   Audit logging.
-   PII redaction in logs.

### Operations

-   Separate production secrets.
-   Least-privilege service accounts.
-   Container image scanning.
-   Patch management.
-   Centralized monitoring.
-   Incident response runbook.
-   Backup restore drills.
-   Security testing before release.

## 17.3 Indian privacy and compliance planning

The product must be configurable to support the Digital Personal Data
Protection Act, 2023 and applicable rules/notifications in force at
deployment time.

Plan for: - Clear privacy notice. - Purpose limitation. - Data
minimization. - Appropriate lawful processing basis. - Consent records
where consent is relied upon. - Retention and deletion. - Data principal
request handling. - Processor/subprocessor agreements. - Breach
response. - Access control. - Auditability. - Cross-border storage
configuration where contractually or legally required.

Do not claim the product is automatically compliant merely because these
features exist. Customer configuration, contracts, operational practice
and current legal requirements matter.

Aadhaar must not be mandatory by default. Avoid collecting full Aadhaar
numbers or copies unless the customer has established a valid, necessary
and lawful process. Provide alternative ID types.

------------------------------------------------------------------------

# 18. Audit, Reporting and Emergency Management

## 18.1 Audit events

Record: - Login success/failure. - User/session creation and
revocation. - Role and permission changes. - Employee
activation/deactivation. - Booking creation/amendment/cancellation. -
Approval/rejection. - ID document upload/review/view/download. - Pass
issuance/revocation. - QR validation result. - Entry and exit. - Manual
exception. - Device registration/revocation. - Export
generation/download. - Retention and deletion. - Support access.

Audit records should be append-only to normal application roles. Avoid
storing full ID document contents, OTPs or secrets in audit metadata.

## 18.2 Reports

-   Daily visitor register.
-   Date-range visitor register.
-   Currently inside visitors.
-   Visitor-wise history.
-   Employee-wise visits.
-   Department-wise visits.
-   Location-wise visits.
-   Gate-wise events.
-   Rejected and cancelled visits.
-   No-show report.
-   Walk-in report.
-   Delayed checkout.
-   Manual override report.
-   Document review pending.
-   Security activity.
-   Audit report.

Exports must be permission-controlled, logged, time-limited and
protected against bulk data leakage.

## 18.3 Emergency evacuation

Provide a fast emergency register: - Current visitors inside. - Visitor
name and photo. - Host employee. - Entry time. - Entry gate. - Visit
purpose. - Checkout state.

The emergency register must be available to authorized roles and
printable. If the live backend is unavailable, the organization needs a
documented fallback process; a cached list must clearly show its last
refresh time.

------------------------------------------------------------------------

# 19. SaaS Billing and Entitlements

## 19.1 Commercial dimensions

-   Active employee count.
-   Number of locations.
-   Number of gates.
-   Number of reception/security operators.
-   Monthly visitor volume.
-   Document storage.
-   Retention period.
-   Advanced reports.
-   Custom branding.
-   Advanced workflow.
-   Hardware adapters.
-   Dedicated deployment.

Avoid a pricing model that charges only per visitor. It may discourage
organizations from recording every visitor.

## 19.2 Entitlement enforcement

Create a centralized entitlement service. Example entitlements:

``` text
max_employees
max_locations
max_gates
max_operators
monthly_visitors
storage_gb
advanced_reports
custom_branding
api_access
hardware_integrations
dedicated_deployment
```

The backend is authoritative. UI hiding is not enforcement.

Define grace periods, overage behaviour, suspension policy and data
export rights. Never delete customer visitor records merely because a
subscription expires.

------------------------------------------------------------------------

# 20. Hardware Integration Roadmap

The initial product must function without hardware.

Define provider-neutral interfaces:

``` go
type QRScanner interface {
    DeviceID() string
    Status(ctx context.Context) (DeviceStatus, error)
}

type AccessController interface {
    AuthorizeEntry(ctx context.Context, gateID, passID string) error
    AuthorizeExit(ctx context.Context, gateID, passID string) error
    GetStatus(ctx context.Context) (DeviceStatus, error)
}

type BadgePrinter interface {
    PrintBadge(ctx context.Context, job BadgePrintJob) error
}
```

Potential future integrations: - USB QR scanners. - Android handheld
scanners. - Webcam scanners. - Thermal badge printers. - RFID readers. -
Biometric terminals. - Door controllers. - Turnstiles.

Do not assume every device supports the same protocol. Implement
separate adapters with capability discovery, health monitoring, retries
and audit. Hardware failure must not corrupt the visit state.

------------------------------------------------------------------------

# 21. Observability, Deployment and Operations

## 21.1 Observability

-   Structured JSON logs.
-   Request ID and trace ID.
-   Metrics for API latency and error rates.
-   Metrics for QR validation latency.
-   Gate event success/denial counts.
-   Notification delivery status.
-   Background job queue depth.
-   Database pool health.
-   Object storage errors.
-   Mobile crash monitoring.
-   Alerts for abnormal scan patterns.

Use OpenTelemetry-compatible traces and metrics.

## 21.2 Deployment topology

### SaaS

``` text
Internet
  └── CDN / WAF
       └── Load Balancer
            ├── Next.js applications
            └── Go API instances
                 ├── PostgreSQL
                 ├── Redis
                 ├── Object Storage
                 └── Background Workers
```

Use managed PostgreSQL where possible. Use separate production, staging
and development environments.

### Dedicated deployment

-   Separate tenant/customer infrastructure.
-   Separate database.
-   Separate object storage or customer-controlled bucket.
-   Separate encryption keys and secrets.
-   Customer-specific domain.
-   Same application image and migration system.
-   Centralized optional update channel.
-   Customer-controlled backup/restore policy.
-   Explicit support access procedure.

## 21.3 Docker services

``` text
api
worker
admin-web
reception-web
visitor-pwa
postgres
redis
object-storage (development/self-hosted option)
document-scanner
reverse-proxy
```

Production may use managed services rather than self-hosting every
dependency.

## 21.4 Backup and recovery

-   Automated PostgreSQL backups.
-   Point-in-time recovery where available.
-   Object storage versioning where appropriate.
-   Encrypted backup copies.
-   Restore drills.
-   Documented RPO/RTO by plan.
-   Separate backup credentials.
-   Backup monitoring.
-   Tenant export procedure.

------------------------------------------------------------------------

# 22. Testing Strategy

## 22.1 Unit tests

-   Booking state transitions.
-   Approval authorization.
-   Pass issuance rules.
-   QR token validation.
-   Visitor identity verification.
-   ID document review.
-   Entry/exit policy.
-   Tenant authorization.
-   Subscription entitlements.

## 22.2 Integration tests

-   PostgreSQL migrations.
-   RLS policies.
-   Redis jobs.
-   Object storage uploads.
-   Malware scanning.
-   SMS/email adapters.
-   Push notification adapter.
-   Transactional outbox.
-   Idempotency.
-   Concurrent entry attempts.
-   Concurrent exit attempts.

## 22.3 End-to-end tests

1.  Visitor registers with mobile.
2.  Visitor registers with email.
3.  Visitor uploads ID.
4.  Meeting person approves.
5.  Reception verifies ID.
6.  Pass is issued.
7.  Security scans and authorizes entry.
8.  Security scans and authorizes exit.
9.  Booking is marked completed.
10. Audit and reports reflect the lifecycle.

Also test: - Rejected booking. - Expired booking. - Revoked pass. -
Duplicate QR scan. - Wrong gate. - Blocked visitor. - Employee
deactivation. - Visitor contact without email. - Visitor contact without
mobile. - Walk-in. - Accompanying visitors. - Network outage. -
Unauthorized tenant access.

## 22.4 Performance and concurrency

Benchmark: - Public booking submission. - OTP challenge and
verification. - QR validation. - Entry/exit transaction. -
Current-inside dashboard. - Bulk report generation. - Concurrent gate
scans.

Test concurrency around one pass being scanned simultaneously at
multiple devices. Only one entry transition may succeed.

## 22.5 Security testing

-   OWASP ASVS-aligned application testing.
-   OWASP API Security Top 10.
-   Mobile application security testing.
-   Cross-tenant authorization testing.
-   RLS bypass testing.
-   Object storage access testing.
-   Token replay testing.
-   Dependency and container scanning.
-   Penetration test before enterprise launch.

------------------------------------------------------------------------

# 23. Development Milestones

The timeline is indicative and assumes a capable team with parallel
frontend/backend work.

  Phase   Scope                                        Estimate
  ------- ------------------------------------------ ----------
  0       Requirements, UX, repo setup                   1 week
  1       Foundation, tenant, auth, RBAC                2 weeks
  2       Organization and employee                     2 weeks
  3       Visitor, contact verification, documents      2 weeks
  4       Booking and approval                          2 weeks
  5       Pass and QR lifecycle                         2 weeks
  6       Reception and gate operations                 3 weeks
  7       Employee and security apps, visitor PWA       4 weeks
  8       Reports, emergency, SaaS billing              3 weeks
  9       Security hardening, deployment, UAT           2 weeks

A realistic initial production programme is approximately 22--24 weeks
for a capable team. Hardware integration is a separate later milestone.

## 23.1 Release gates

### MVP

-   Tenant setup.
-   Employee directory.
-   Visitor booking.
-   Meeting-person approval.
-   ID document upload and manual verification.
-   QR pass.
-   Reception QR scan.
-   Entry and exit.
-   Basic reports.
-   Employee app.
-   Security app.
-   Visitor PWA.

### Enterprise release

-   Multi-company/location/building.
-   Advanced RBAC.
-   Multiple gates.
-   Emergency register.
-   Audit exports.
-   Advanced reports.
-   SSO.
-   Retention controls.
-   Dedicated deployment automation.
-   Advanced device management.

### Later release

-   Access control hardware.
-   Turnstile integration.
-   RFID.
-   Badge printer adapters.
-   Advanced offline mode.
-   WhatsApp integration.
-   Visitor wallet passes.
-   Advanced analytics.

------------------------------------------------------------------------

# 24. Claude Code Development Instructions

## 24.1 Non-negotiable rules for Claude Code

1.  Read this entire blueprint before writing implementation code.
2.  Inspect the existing repository before changing anything.
3.  Do not overwrite existing code blindly.
4.  Create `docs/architecture/`, `docs/api/`, `docs/security/` and
    `docs/decisions/`.
5.  Maintain an implementation checklist.
6.  Use small, reviewable commits.
7.  Generate migrations before implementing dependent repositories.
8.  Do not bypass tenant scope in repositories.
9.  Do not use raw SQL string concatenation.
10. Do not store raw OTPs, QR tokens or refresh tokens.
11. Do not expose ID documents publicly.
12. Do not automatically authorize entry after QR decoding.
13. Do not implement exit as a simple status update; use a transactional
    visit session.
14. Add tests with every feature.
15. Update OpenAPI whenever API behaviour changes.
16. Keep frontend types synchronized with OpenAPI.
17. Use environment variables and secret management.
18. Never put secrets in source control.
19. Do not claim a feature is complete without tests.
20. Never disable a failing test merely to make the build green.
21. Do not prematurely split the modular monolith into microservices.
22. Do not implement hardware-specific code in core domain services.
23. Do not claim legal compliance without a separate review.
24. Stop and report if a requirement conflicts with this blueprint;
    propose an ADR before changing architecture.

## 24.2 Required repository documentation

``` text
docs/
├── product/
│   ├── requirements.md
│   ├── personas.md
│   └── workflows.md
├── architecture/
│   ├── system-architecture.md
│   ├── backend-architecture.md
│   ├── frontend-architecture.md
│   ├── mobile-architecture.md
│   ├── tenant-isolation.md
│   └── data-model.md
├── api/
│   └── openapi.yaml
├── security/
│   ├── threat-model.md
│   ├── access-control.md
│   ├── document-security.md
│   └── privacy-retention.md
├── decisions/
│   └── ADR-*.md
├── testing/
│   └── test-strategy.md
└── operations/
    ├── deployment.md
    ├── backup-recovery.md
    └── monitoring.md
```

## 24.3 Development prompts

Execute these prompts sequentially. Do not ask Claude Code to build the
entire platform in one massive generation request.

### Prompt 0 --- Repository inspection and project setup

``` text
Read the complete GatePass 360 development blueprint.

First inspect the repository, existing files, package managers, runtime versions,
coding conventions, deployment setup and existing functionality.

Do not overwrite or delete existing code.

Prepare:
1. Repository assessment.
2. Proposed monorepo structure.
3. Development environment specification.
4. Architecture documentation.
5. ADR list.
6. Implementation plan with dependencies.
7. Security risk register.
8. Task checklist.

Identify conflicts between the existing repository and the blueprint.
Do not begin business feature implementation until the assessment is documented.

Create a root README with setup and development instructions.
```

### Prompt 1 --- Monorepo foundation

``` text
Implement the GatePass 360 monorepo foundation.

Create:
- Go backend.
- Next.js admin application.
- Next.js reception application.
- Next.js visitor PWA.
- Expo employee mobile application.
- Expo security mobile application.
- Shared API client and UI packages.
- Docker Compose development environment.
- Environment variable examples.
- CI pipeline.
- Lint, format and test commands.

Use TypeScript strict mode.
Use a consistent Go project layout.
Use PostgreSQL and Redis.
Do not implement visitor business workflows yet.

Provide successful build and test output.
```

### Prompt 2 --- PostgreSQL schema and tenant isolation

``` text
Implement the complete PostgreSQL schema from the blueprint.

Create ordered, reversible migrations where practical.

Implement:
- Tenant and company hierarchy.
- Locations, buildings, floors, departments.
- Users, employees and identities.
- Roles and permissions.
- Visitor records and contacts.
- Documents and reviews.
- Bookings and approvals.
- Passes and templates.
- Gates, devices, sessions and events.
- Audit and notifications.
- Outbox and idempotency.
- Subscription and entitlements.

Add:
- Foreign keys.
- Tenant-aware composite constraints.
- Appropriate indexes.
- RLS policies.
- Updated-at management.
- Partial unique indexes.
- Data integrity checks.

Use a non-owner application role for RLS testing.
Write integration tests that prove tenant A cannot read or modify tenant B data.
Do not proceed until migrations and isolation tests pass.
```

### Prompt 3 --- Authentication and RBAC

``` text
Implement authentication and authorization.

Requirements:
- Employee/operator login.
- Visitor mobile or email verification.
- OTP or email challenge expiry and single use.
- Refresh token rotation.
- Hashed refresh tokens.
- Session revocation.
- MFA foundation for privileged accounts.
- User and device session management.
- Granular permissions.
- Resource and location scope.
- Tenant isolation.

Implement middleware and policy services.
Do not trust tenant IDs or role names supplied by the client.
Add tests for privilege escalation, inactive employees, revoked sessions
and cross-tenant access.
```

### Prompt 4 --- Organization and employee management

``` text
Implement company, location, building, floor, department and employee modules.

Features:
- CRUD with validation.
- Employee invitations.
- Employee activation/deactivation.
- Department assignment.
- Location assignment.
- Meeting-person directory.
- Employee search.
- Role assignment.
- CSV import with validation and error report.

Ensure inactive employees cannot approve new bookings.
Add audit events and tests.
```

### Prompt 5 --- Visitor identity and document management

``` text
Implement visitor identity and document management.

Visitor contact must support mobile OR email.
Neither channel should be universally required if tenant policy permits
reception-created visitors.

Implement:
- Visitor profile.
- Contact verification.
- Duplicate suggestions without unsafe automatic merging.
- Visitor photograph.
- Identity document upload.
- S3-compatible storage interface.
- Quarantine and malware scanning.
- MIME and file signature validation.
- Manual reception document review.
- Verified/rejected status.
- Document version history.
- Access audit.
- Retention metadata.

Use private object storage.
Do not expose permanent document URLs.
Do not store full identity numbers unless specifically required.
Write upload, authorization, malware and access-control tests.
```

### Prompt 6 --- Booking and approval engine

``` text
Implement visitor booking and approval workflows.

Features:
- Public tenant booking.
- Location selection.
- Meeting-person selection.
- Visitor information.
- Mobile/email verification.
- Visit purpose and schedule.
- Document attachment.
- Booking lifecycle.
- Meeting-person approval/rejection.
- Approval comments.
- Cancellation.
- Rescheduling.
- Reminder and expiry jobs.
- Walk-in booking.

Only the designated meeting person may approve by default.
Use database transactions for decisions.
Use transactional outbox for notifications.
Test every valid and invalid state transition.
```

### Prompt 7 --- QR and pass engine

``` text
Implement digital visitor pass and QR engine.

Requirements:
- Cryptographically secure random opaque tokens.
- Store token hashes only.
- Pass validity.
- Pass revocation.
- Reissue and old-token invalidation.
- Tenant-specific pass templates.
- PDF pass.
- Visitor ID card.
- QR code rendering.
- Secure visitor pass page.

Never encode visitor PII in the QR.
Never return ID documents from public pass endpoints.
Implement replay, expiry, revocation and duplicate-use tests.
```

### Prompt 8 --- Reception and gate operations

``` text
Implement reception and gate operations.

Features:
- Reception dashboard.
- Booking search.
- QR validation.
- Visitor identity display.
- Manual ID verification.
- Separate validation and entry authorization.
- Atomic check-in.
- Exit QR scan.
- Atomic checkout.
- Current-inside visitor list.
- Walk-in processing.
- Gate and device authorization.
- Manual exception with mandatory reason.
- Audit events.

Prevent two simultaneous entry scans from opening two sessions.
Prevent duplicate exit transitions.
Add concurrency tests using PostgreSQL.
```

### Prompt 9 --- Next.js admin and reception

``` text
Implement Next.js admin and reception applications.

Admin modules:
- Dashboard.
- Organization.
- Employees.
- Visitors.
- Bookings.
- Gates.
- Devices.
- Pass templates.
- Reports.
- Settings.
- RBAC.
- Audit logs.

Reception modules:
- Dashboard.
- QR scanner.
- Visitor search.
- ID document review.
- Walk-in registration.
- Entry/exit.
- Current visitors.
- Badge printing.

Use shared generated API types.
Use accessible UI components.
Use responsive layouts.
Do not rely on hidden navigation as authorization.
Implement loading, empty, error and permission-denied states.
```

### Prompt 10 --- Visitor PWA

``` text
Implement the visitor-facing Next.js PWA.

Features:
- Tenant-branded booking.
- Mobile or email verification.
- Visitor details.
- Meeting person and location.
- Visit schedule and purpose.
- ID upload.
- Booking submission.
- Booking status.
- QR pass display.
- Cancellation/reschedule where permitted.
- Privacy notice.

Use mobile-first accessible forms.
Do not cache identity documents or sensitive API responses.
Do not require app installation.
Test mobile viewport and keyboard accessibility.
```

### Prompt 11 --- Employee Expo app

``` text
Implement the Expo employee application.

Screens:
- Authentication.
- Dashboard.
- Pending approvals.
- Booking detail.
- Approve/reject.
- Upcoming visitors.
- Current visitors.
- History.
- Create invitation.
- Notifications.
- Profile.

Implement secure token storage, push notifications and deep links.
Use the shared API client.
Ensure employee approval authorization is enforced by the backend.
Add unit and end-to-end tests.
```

### Prompt 12 --- Security Expo app

``` text
Implement the Expo security application.

Screens:
- Authentication.
- Device registration.
- Gate assignment.
- QR scanner.
- Scan result.
- Identity check.
- Entry authorization.
- Exit authorization.
- Current-inside visitors.
- Gate events.
- Emergency register.
- Exception workflow.

Implement camera permissions, flashlight, duplicate-scan prevention,
idempotency, device revocation and session timeout.

Never automatically authorize entry after decoding a QR.
Use the backend as the authoritative access decision engine.
```

### Prompt 13 --- Notifications and background jobs

``` text
Implement notification and worker infrastructure.

Adapters:
- SMS.
- Email.
- Expo push.
- Optional WhatsApp provider interface.

Implement:
- Transactional outbox.
- Retry policy.
- Dead-letter state.
- Delivery logs.
- Templates.
- Booking reminders.
- Approval notifications.
- Visitor arrival.
- Entry/exit notifications.
- Delayed checkout.
- Emergency notifications.

Notification failure must not roll back an already committed business transaction.
Add worker reliability and idempotency tests.
```

### Prompt 14 --- Reports and emergency management

``` text
Implement reporting and emergency visitor management.

Reports:
- Daily visitor register.
- Date-range register.
- Currently inside.
- Employee-wise.
- Department-wise.
- Location-wise.
- Gate-wise.
- Rejected/cancelled/no-show.
- Manual exceptions.
- Audit events.

Implement CSV/XLSX/PDF exports as appropriate.
Enforce export permissions and audit every download.

Emergency register must show all currently inside visitors with host,
entry time and gate, and clearly show data freshness.
```

### Prompt 15 --- SaaS billing and dedicated deployment

``` text
Implement subscription plans, entitlements and deployment configuration.

Implement:
- Plan definitions.
- Tenant subscription.
- Entitlement evaluation.
- Employee/location/gate limits.
- Visitor usage counters.
- Storage usage.
- Grace periods.
- Subscription suspension behaviour.
- Customer data export.

Prepare dedicated deployment automation using the same application code
and migration process as SaaS.

Never delete customer records due to subscription expiry.
```

### Prompt 16 --- Security hardening and production readiness

``` text
Perform a full production-readiness review.

Test:
- Tenant isolation.
- RLS.
- RBAC.
- Authentication.
- Session revocation.
- OTP abuse.
- QR replay.
- Pass expiry and revocation.
- Simultaneous entry and exit.
- Object storage exposure.
- Malware upload.
- API rate limiting.
- Audit integrity.
- Backup and restore.
- Notification retries.
- Mobile secure storage.
- PWA caching.
- Dependency vulnerabilities.

Fix actual issues rather than suppressing tests.
Prepare:
- Deployment guide.
- Monitoring dashboards.
- Alerts.
- Backup/restore runbook.
- Incident response runbook.
- UAT checklist.
- Release checklist.
- Known limitations.
```

------------------------------------------------------------------------

# 25. Definition of Done

A module is not complete merely because the UI looks correct.

Each module must have: - Database migration. - Domain/service logic. -
API contract. - Authorization checks. - Tenant isolation. - Input
validation. - Error handling. - Audit requirements. - Unit tests. -
Integration tests. - UI implementation. - Loading and failure states. -
Documentation. - Security review appropriate to its risk.

The full MVP is complete only when a real end-to-end visitor journey
succeeds:

``` text
Visitor booking
   → Contact verification
   → ID upload
   → Meeting-person approval
   → Reception ID verification
   → QR pass activation
   → Security entry scan
   → Entry authorization
   → Visitor inside
   → Exit QR scan
   → Checkout
   → Audit and reporting
```

------------------------------------------------------------------------

# 26. Final Technical Recommendations

1.  **Keep the backend a modular monolith initially.** Microservices
    would increase deployment, observability and debugging costs without
    solving an actual early-stage problem.
2.  **Use PostgreSQL as the single source of truth.** Redis is an
    operational support component, not a second business database.
3.  **Make the visitor PWA frictionless.** An occasional visitor should
    not need to install software.
4.  **Separate employee and security mobile applications.** Their
    permissions, screens and operational risks are different.
5.  **Separate QR validation from authorization.** This is a physical
    security system, not a QR display application.
6.  **Use transactional database operations for entry and exit.**
    Duplicate scans and race conditions are real-world failure modes.
7.  **Keep identity documents private.** Document access should be more
    restricted than ordinary visitor profile access.
8.  **Design tenant isolation before building business modules.**
    Retrofitting it later is expensive and dangerous.
9.  **Use the same codebase for SaaS and dedicated deployments.** Avoid
    customer-specific forks.
10. **Do hardware integration after the software workflow is stable.**
    Hardware must extend the product, not dictate its architecture.

**Recommended first production target:** A small-to-medium office
deployment with one or more gates, online pre-registration,
meeting-person approval, manual ID verification, QR-based entry/exit and
employee/security mobile applications. Expand enterprise functionality
without changing the core domain model.
