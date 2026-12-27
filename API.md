# GatePass 360 API

<!-- Written by `pnpm generate`. Do not change it by hand: change backend/api/openapi.yaml. -->

160 operations, version 0.4.0. This page is made from the contract in
[backend/api/openapi.yaml](backend/api/openapi.yaml), and the tests of the backend compare every answer with that contract.
What the product does is in [FEATURES.md](FEATURES.md).

GatePass's own apps use this API. **It is not open to other programs yet**: there are no keys for them.

## How it works

- Addresses start with `/api/v1`. On a developer's computer that is `http://localhost:8080/api/v1`.
- Requests and answers are JSON in UTF-8, except for files. Unknown fields are refused.
- Times are RFC 3339, such as `2026-12-27T09:30:00+05:30`. Identifiers are UUIDs.
- **Signing in:** `POST /auth/login` gives an access token. Send it as `Authorization: Bearer <token>`. It works for a few
  minutes; `POST /auth/refresh` exchanges the refresh token for new ones. Browsers get the refresh token as a cookie that
  scripts cannot read, and send the header `X-GatePass-Client: web` with it.
- **Two-step verification:** while `next` in the answer is not `none`, the token works only for that step and to sign out.
- **Permissions** are in brackets behind the title of an operation, such as `(visitor.read)`. They count at the places that
  the person's roles cover. Something at another place, or in another organization, answers `404`.
- **Lists** come in pages. Send `next_cursor` of one page as `cursor` to get the next. It is null on the last page.
- **Repeating a request** whose answer got lost: send the same `Idempotency-Key` where an operation takes one.
- Mobile apps name themselves in `X-GatePass-App`, such as `security_mobile/1.4.0`. A version that is too old gets `426`.
- Every answer has an `X-Request-Id`. The logs of the server have it too.

```sh
curl http://localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"tenant":"demo","identifier":"reception@demo.example","password":"gatepass-demo-1","client_type":"web"}'
curl http://localhost:8080/api/v1/reception/dashboard -H 'Authorization: Bearer <access_token>'
```

## Contents

- [Signing in and sessions](#signing-in-and-sessions) (14)
- [Visitors, without an account](#visitors-without-an-account) (17)
- [Reception, visitors and visits](#reception-visitors-and-visits) (34)
- [Organization and settings](#organization-and-settings) (31)
- [Employees and their visits](#employees-and-their-visits) (20)
- [Roles, accounts and company sign-in](#roles-accounts-and-company-sign-in) (16)
- [The gate](#the-gate) (10)
- [Gate devices](#gate-devices) (4)
- [Messages](#messages) (5)
- [Reports](#reports) (3)
- [Plan and copies of the data](#plan-and-copies-of-the-data) (4)
- [Audit log](#audit-log) (1)
- [Mobile apps](#mobile-apps) (1)
- [Errors](#errors)
- [Shared structures](#shared-structures)

## Signing in and sessions

- [`POST /auth/login`](#post-authlogin) Sign in with a password
- [`POST /auth/refresh`](#post-authrefresh) Exchange a refresh token for new tokens
- [`POST /auth/logout`](#post-authlogout) End the current session
- [`POST /auth/password/forgot`](#post-authpasswordforgot) Request a password reset link
- [`POST /auth/password/set`](#post-authpasswordset) Choose a password with an invitation or reset link
- [`POST /auth/company/start`](#post-authcompanystart) Begin to sign in with a company account
- [`POST /auth/company/finish`](#post-authcompanyfinish) Sign in with the code that the provider gave
- [`POST /auth/mfa/enroll`](#post-authmfaenroll) Create an authenticator secret
- [`POST /auth/mfa/verify`](#post-authmfaverify) Complete sign-in with an authenticator code
- [`GET /auth/me`](#get-authme) The signed-in user
- [`PUT /auth/push-token`](#put-authpush-token) Get push messages on this phone
- [`DELETE /auth/push-token`](#delete-authpush-token) Stop push messages on this phone
- [`GET /auth/sessions`](#get-authsessions) The user's own sessions
- [`DELETE /auth/sessions/{id}`](#delete-authsessionsid) End one of the user's own sessions

### `POST /auth/login`

Sign in with a password. **No sign-in needed.**

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `tenant` | string | yes | Organization ID |
| `identifier` | string | yes | Work email or mobile number |
| `password` | string | yes |  |
| `client_type` | `web`, `employee_mobile`, `security_mobile` | yes |  |
| `device_token` | string |  |  |

Answer `200`, Tokens. While `next` is not `none`, the access token works only for the MFA and logout endpoints. Browsers get the refresh token as a cookie, never in the body: [Session](#session)

### `POST /auth/refresh`

Exchange a refresh token for new tokens. **No sign-in needed.**

Mobile apps send the token in the body. Browsers send the cookie set at sign-in
together with the header X-GatePass-Client. Reusing an old token ends the session.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `X-GatePass-Client` | header | `web` |  |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `refresh_token` | string |  |  |

Answer `200`, Tokens. While `next` is not `none`, the access token works only for the MFA and logout endpoints. Browsers get the refresh token as a cookie, never in the body: [Session](#session)

### `POST /auth/logout`

End the current session.

Answer `204`, Signed out

### `POST /auth/password/forgot`

Request a password reset link. **No sign-in needed.**

The answer is the same whether or not the account exists.

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `tenant` | string | yes |  |
| `identifier` | string | yes |  |

Answer `202`, A link is sent if the account exists

### `POST /auth/password/set`

Choose a password with an invitation or reset link. **No sign-in needed.**

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `token` | string | yes |  |
| `password` | string, at least 12 characters, up to 128 characters | yes |  |

Answer `204`, Password set and all sessions ended

### `POST /auth/company/start`

Begin to sign in with a company account. **No sign-in needed.**

For the web apps. The browser opens the address, where the person signs in, and comes
back to /company-sign-in of the same app with a code. A cookie ties the end to this
browser. It lasts ten minutes. 404 NO_COMPANY_SIGN_IN: the organization has not set it up.

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `tenant` | string | yes |  |
| `app` | `admin`, `reception` | yes |  |

Answer `200`, Where to go

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `url` | string (uri) | yes |  |

### `POST /auth/company/finish`

Sign in with the code that the provider gave. **No sign-in needed.**

Needs the cookie from the start and the X-GatePass-Client header. Each start serves one
try. 403 NO_ACCOUNT: nobody here has this account. 422 COMPANY_SIGN_IN_FAILED: start
again. 502 COMPANY_SIGN_IN_SETUP: the provider refuses GatePass. 503
COMPANY_SIGN_IN_UNAVAILABLE: it does not answer.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `X-GatePass-Client` | header | `web` | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `state` | string | yes |  |
| `code` | string | yes |  |

Answer `200`, Tokens. While `next` is not `none`, the access token works only for the MFA and logout endpoints. Browsers get the refresh token as a cookie, never in the body: [Session](#session)

### `POST /auth/mfa/enroll`

Create an authenticator secret.

It takes effect once a code from it is verified.

Answer `200`, Secret for the authenticator app

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `secret` | string | yes |  |
| `otpauth_url` | string | yes |  |

### `POST /auth/mfa/verify`

Complete sign-in with an authenticator code.

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `code` | string | yes |  |

Answer `200`, Tokens. While `next` is not `none`, the access token works only for the MFA and logout endpoints. Browsers get the refresh token as a cookie, never in the body: [Session](#session)

### `GET /auth/me`

The signed-in user.

Answer `200`, The signed-in user: [Me](#me)

### `PUT /auth/push-token`

Get push messages on this phone.

For the employee app. The token belongs to the session, so messages stop when the
caller signs out. A token that another session had moves to this one.

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `token` | string | yes | For example `ExponentPushToken[xxxxxxxxxxxxxxxxxxxxxx]`. |
| `platform` | `ios`, `android` | yes |  |

Answer `204`, Done

### `DELETE /auth/push-token`

Stop push messages on this phone.

Answer `204`, Done

### `GET /auth/sessions`

The user's own sessions.

Answer `200`, Live sessions

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [UserSession](#usersession) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `DELETE /auth/sessions/{id}`

End one of the user's own sessions.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Session ended

## Visitors, without an account

- [`POST /auth/visitor/challenge`](#post-authvisitorchallenge) Send a verification code to a visitor
- [`POST /auth/visitor/verify`](#post-authvisitorverify) Check a visitor's code
- [`GET /public/{tenantSlug}/config`](#get-publictenantslugconfig) What the public booking page shows
- [`GET /public/{tenantSlug}/locations`](#get-publictenantsluglocations) Where visitors can come
- [`GET /public/{tenantSlug}/employees`](#get-publictenantslugemployees) Find the person to meet
- [`GET /public/{tenantSlug}/categories`](#get-publictenantslugcategories) Types of visit to choose from
- [`POST /public/{tenantSlug}/bookings`](#post-publictenantslugbookings) Ask for a visit
- [`GET /public/bookings/{publicToken}`](#get-publicbookingspublictoken) Follow a visit
- [`GET /public/passes/{passToken}`](#get-publicpassespasstoken) Open a pass
- [`GET /public/passes/{passToken}/pdf`](#get-publicpassespasstokenpdf) The pass as a file to save or print
- [`POST /public/bookings/{publicToken}/cancel`](#post-publicbookingspublictokencancel) Call a visit off
- [`POST /public/bookings/{publicToken}/reschedule`](#post-publicbookingspublictokenreschedule) Ask for another time
- [`POST /public/bookings/{publicToken}/documents`](#post-publicbookingspublictokendocuments) Start the upload of an identity document for a visit
- [`POST /public/bookings/{publicToken}/documents/{id}/complete`](#post-publicbookingspublictokendocumentsidcomplete) Tell that the file has been sent
- [`POST /public/{tenantSlug}/documents/presign`](#post-publictenantslugdocumentspresign) Start an upload by a visitor who has verified a contact
- [`POST /public/{tenantSlug}/documents/{id}/complete`](#post-publictenantslugdocumentsidcomplete) Tell that the file has been sent
- [`POST /public/{tenantSlug}/documents/{id}/status`](#post-publictenantslugdocumentsidstatus) Ask whether the file passed its safety check

### `POST /auth/visitor/challenge`

Send a verification code to a visitor. **No sign-in needed.**

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `tenant` | string | yes |  |
| `type` | [ContactType](#contacttype) | yes |  |
| `value` | string | yes |  |

Answer `201`, Code sent

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `challenge_id` | string (uuid) | yes |  |
| `expires_at` | string (date-time) | yes |  |
| `resend_after` | string (date-time) | yes |  |

### `POST /auth/visitor/verify`

Check a visitor's code. **No sign-in needed.**

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `tenant` | string | yes |  |
| `challenge_id` | string (uuid) | yes |  |
| `code` | string | yes |  |

Answer `200`, Contact verified. The token works once, for this contact only

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `verification_token` | string | yes |  |
| `expires_at` | string (date-time) | yes |  |

### `GET /public/{tenantSlug}/config`

What the public booking page shows. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `tenantSlug` | path | string | yes |  |

Answer `200`, Public settings

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `name` | string | yes |  |
| `slug` | string | yes |  |
| `timezone` | string | yes |  |
| `brand_color` | string or null | yes |  |
| `privacy_notice` | string or null | yes |  |
| `privacy_notice_version` | integer | yes |  |
| `booking_enabled` | boolean | yes |  |

### `GET /public/{tenantSlug}/locations`

Where visitors can come. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `tenantSlug` | path | string | yes |  |

Answer `200`, Active locations

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of object | yes |  |
| `items[].id` | string (uuid) | yes |  |
| `items[].name` | string | yes |  |
| `items[].timezone` | string | yes |  |
| `items[].address` | [Address](#address) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `GET /public/{tenantSlug}/employees`

Find the person to meet. **No sign-in needed.**

Matches the start of any word of a name. Shows at most 10 people and no contact
details, and is rate limited, so that nobody can copy the directory.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `tenantSlug` | path | string | yes |  |
| `search` | query | string, at least 3 characters | yes |  |
| `location_id` | query | string (uuid) |  | Only people who work here |

Answer `200`, People who accept visitors

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [MeetingPerson](#meetingperson) | yes |  |
| `more` | boolean | yes | More people match. Type more of the name |

### `GET /public/{tenantSlug}/categories`

Types of visit to choose from. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `tenantSlug` | path | string | yes |  |

Answer `200`, Types

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [VisitCategory](#visitcategory) | yes |  |

### `POST /public/{tenantSlug}/bookings`

Ask for a visit. **No sign-in needed.**

Takes the documents that were uploaded with the same verification into the visitor's
record. The answer never says whether the visitor was known already.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `tenantSlug` | path | string | yes |  |
| `Idempotency-Key` | header | string, at least 8 characters, up to 200 characters |  | A random value, the same when a request is repeated because its answer got lost. The repeated request then finds the booking of the first one. It works for 24 hours. |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `location_id` | string (uuid) | yes |  |
| `purpose` | string, up to 200 characters | yes |  |
| `scheduled_start` | string (date-time) | yes |  |
| `scheduled_end` | string (date-time) | yes |  |
| `category_id` | string (uuid) or null |  | The type of visit. It decides whether an identity document is needed |
| `companions` | list of object |  | People who come along |
| `companions[].full_name` | string, up to 120 characters | yes |  |
| `meeting_employee_id` | string (uuid) | yes |  |
| `visitor` | object | yes |  |
| `visitor.full_name` | string, up to 120 characters | yes |  |
| `visitor.organization_name` | string, up to 120 characters or null |  |  |
| `visitor.contact` | object | yes |  |
| `visitor.contact.type` | [ContactType](#contacttype) | yes |  |
| `visitor.contact.value` | string | yes |  |
| `visitor.contact.verification_token` | string | yes | From the verification of this contact. It works once |
| `document_ids` | list of string (uuid) |  |  |
| `privacy_notice_version` | integer (int32) or null |  | The notice that the visitor accepted. Needed if there is one |

Answer `201`, The request was sent to the meeting person

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `public_token` | string | yes | The key to this booking. Whoever has it can follow and change the visit |

### `GET /public/bookings/{publicToken}`

Follow a visit. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `publicToken` | path | string | yes |  |

Answer `200`, The visit, without anybody's contact details: [PublicBooking](#publicbooking)

### `GET /public/passes/{passToken}`

Open a pass. **No sign-in needed.**

For whoever has the code. It never contains contact details, a photograph or anything
from an identity document. Once a pass is over, `pass` is empty.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `passToken` | path | string | yes |  |

Answer `200`, The pass: [PublicPass](#publicpass)

### `GET /public/passes/{passToken}/pdf`

The pass as a file to save or print. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `passToken` | path | string | yes |  |

Answer `200`, A PDF file with one page of A6: a file, `application/pdf`

### `POST /public/bookings/{publicToken}/cancel`

Call a visit off. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `publicToken` | path | string | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `reason` | string, up to 300 characters or null |  |  |

Answer `204`, Done

### `POST /public/bookings/{publicToken}/reschedule`

Ask for another time. **No sign-in needed.**

The meeting person has to agree again, also if the visit was approved.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `publicToken` | path | string | yes |  |

Send: [Reschedule](#reschedule)

Answer `204`, Done

### `POST /public/bookings/{publicToken}/documents`

Start the upload of an identity document for a visit. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `publicToken` | path | string | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `document_type` | [DocumentType](#documenttype) | yes |  |
| `mime_type` | [DocumentMimeType](#documentmimetype) | yes |  |
| `file_size_bytes` | integer (int64), from 1, to 10485760 | yes |  |
| `replaces` | string (uuid) |  |  |
| `privacy_notice_version` | integer (int32) or null |  | Needed while privacy_notice of the booking is set |

Answer `201`, Where to send the file: [DocumentUpload](#documentupload)

### `POST /public/bookings/{publicToken}/documents/{id}/complete`

Tell that the file has been sent. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `publicToken` | path | string | yes |  |
| `id` | path | string (uuid) | yes |  |

Answer `200`, Where the file is now: [DocumentStatus](#documentstatus)

### `POST /public/{tenantSlug}/documents/presign`

Start an upload by a visitor who has verified a contact. **No sign-in needed.**

Send the file to the returned link, then call complete. The verification is not used
up, so the same token can submit the booking. A file that never becomes part of a
booking is deleted after a day.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `tenantSlug` | path | string | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `verification_token` | string | yes |  |
| `document_type` | [DocumentType](#documenttype) | yes |  |
| `mime_type` | [DocumentMimeType](#documentmimetype) | yes |  |
| `file_size_bytes` | integer (int64), from 1, to 10485760 | yes |  |
| `replaces` | string (uuid) |  | An earlier version, usually a rejected one |

Answer `201`, Where to send the file: [DocumentUpload](#documentupload)

### `POST /public/{tenantSlug}/documents/{id}/complete`

Tell that the file has been sent. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `tenantSlug` | path | string | yes |  |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `verification_token` | string | yes |  |

Answer `200`, Where the file is now: [DocumentStatus](#documentstatus)

### `POST /public/{tenantSlug}/documents/{id}/status`

Ask whether the file passed its safety check. **No sign-in needed.**

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `tenantSlug` | path | string | yes |  |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `verification_token` | string | yes |  |

Answer `200`, Where the file is now: [DocumentStatus](#documentstatus)

## Reception, visitors and visits

- [`GET /reception/visitors`](#get-receptionvisitors) Visitors the caller may see, sorted by name (visitor.read)
- [`POST /reception/visitors`](#post-receptionvisitors) Register a visitor (visitor.create)
- [`POST /reception/visitors/matches`](#post-receptionvisitorsmatches) Visitors who may be the same person (visitor.read)
- [`GET /reception/visitors/{id}`](#get-receptionvisitorsid) One visitor (visitor.read)
- [`PUT /reception/visitors/{id}`](#put-receptionvisitorsid) Change a visitor (visitor.update)
- [`PUT /reception/visitors/{id}/photo`](#put-receptionvisitorsidphoto) Replace the photograph (visitor.update)
- [`POST /reception/visitors/{id}/contacts/{type}/verify`](#post-receptionvisitorsidcontactstypeverify) Mark a contact as verified (visitor.update)
- [`GET /reception/visitors/{id}/documents`](#get-receptionvisitorsiddocuments) Every version of a visitor's documents, newest first (visitor.document.read)
- [`POST /reception/visitors/{id}/documents`](#post-receptionvisitorsiddocuments) Start the upload of a document (visitor.update)
- [`GET /reception/documents/pending`](#get-receptiondocumentspending) Documents that wait for a decision, oldest first (visitor.document.review)
- [`POST /reception/documents/{id}/complete`](#post-receptiondocumentsidcomplete) Tell that the file has been sent (visitor.update)
- [`POST /reception/documents/{id}/open`](#post-receptiondocumentsidopen) Get a link to the file that works for one minute (visitor.document.read)
- [`POST /reception/documents/{id}/verify`](#post-receptiondocumentsidverify) Accept a document (visitor.document.review)
- [`POST /reception/documents/{id}/reject`](#post-receptiondocumentsidreject) Reject a document, also after it was accepted (visitor.document.review)
- [`GET /reception/visitor-policy`](#get-receptionvisitor-policy) Rules for registering visitors (visitor.read)
- [`GET /admin/restrictions`](#get-adminrestrictions) The restriction list, the latest first (visitor.restrict)
- [`POST /admin/restrictions`](#post-adminrestrictions) Put somebody on the restriction list (visitor.restrict)
- [`POST /admin/restrictions/{id}/lift`](#post-adminrestrictionsidlift) Take an entry off the restriction list (visitor.restrict)
- [`DELETE /admin/visitors/{id}`](#delete-adminvisitorsid) Delete the details of a visitor (visitor.delete)
- [`GET /reception/dashboard`](#get-receptiondashboard) Numbers for today at the caller's locations (booking.read)
- [`GET /reception/dashboard/comparison`](#get-receptiondashboardcomparison) The last 4 weeks and the 4 weeks before, at the caller's locations (booking.read)
- [`GET /reception/bookings`](#get-receptionbookings) Visits at the caller's locations (booking.read)
- [`GET /reception/bookings/{id}`](#get-receptionbookingsid) One visit (booking.read)
- [`POST /reception/bookings/{id}/approve`](#post-receptionbookingsidapprove) Approve a visit (booking.approve.override)
- [`POST /reception/bookings/{id}/reject`](#post-receptionbookingsidreject) Decline a visit, with a reason (booking.approve.override)
- [`POST /reception/bookings/{id}/cancel`](#post-receptionbookingsidcancel) Call a visit off (booking.cancel)
- [`GET /reception/bookings/{id}/passes`](#get-receptionbookingsidpasses) Everybody on a visit with their pass (pass.read)
- [`POST /reception/bookings/{id}/passes`](#post-receptionbookingsidpasses) Give one person a new pass (pass.issue)
- [`GET /reception/passes`](#get-receptionpasses) Issued passes, the latest visit first (pass.read)
- [`POST /reception/passes/{id}/revoke`](#post-receptionpassesidrevoke) Withdraw a pass (pass.revoke)
- [`POST /reception/passes/{id}/print`](#post-receptionpassesidprint) A file to print (pass.issue)
- [`POST /reception/bookings/{id}/reschedule`](#post-receptionbookingsidreschedule) Move a visit (booking.update)
- [`POST /reception/walk-ins`](#post-receptionwalk-ins) Book a registered visitor (booking.create and visitor.create)
- [`GET /reception/visit-categories`](#get-receptionvisit-categories) Types of visit to choose from (booking.create)

### `GET /reception/visitors`

Visitors the caller may see, sorted by name (visitor.read).

Contacts are partly hidden.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `search` | query | string |  | Part of a name or organization, or a whole mobile number or email address |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of visitors

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Visitor](#visitor) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /reception/visitors`

Register a visitor (visitor.create).

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `full_name` | string, up to 120 characters | yes |  |
| `organization` | string, up to 120 characters or null |  |  |
| `mobile` | string or null |  | Numbers without a country code are read as local ones |
| `email` | string or null |  |  |
| `location_id` | string (uuid) or null |  | Where the visitor is registered. Required unless the caller's role covers the whole organization |

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `POST /reception/visitors/matches`

Visitors who may be the same person (visitor.read).

At most 5, among the visitors the caller may see. Nothing is merged: a person decides.

Send: [VisitorFields](#visitorfields)

Answer `200`, Possible matches, the likeliest first

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of object | yes |  |
| `items[].visitor` | [Visitor](#visitor) | yes |  |
| `items[].same` | list of `mobile`, `email`, `full_name` | yes |  |

### `GET /reception/visitors/{id}`

One visitor (visitor.read).

Contacts are complete for callers who may also change the visitor, and partly hidden
for others.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, The visitor: [Visitor](#visitor)

### `PUT /reception/visitors/{id}`

Change a visitor (visitor.update).

A contact that changes loses its verification.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [VisitorFields](#visitorfields)

Answer `204`, Done

### `PUT /reception/visitors/{id}/photo`

Replace the photograph (visitor.update).

At most 2 MB and 2048 by 2048 pixels. The earlier photograph is deleted.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: a file, `image/jpeg`

Answer `204`, Done

### `POST /reception/visitors/{id}/contacts/{type}/verify`

Mark a contact as verified (visitor.update).

Uses up a token from /auth/visitor/verify that was issued for this contact.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |
| `type` | path | `mobile`, `email` | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `verification_token` | string | yes |  |

Answer `204`, Done

### `GET /reception/visitors/{id}/documents`

Every version of a visitor's documents, newest first (visitor.document.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, The documents and the decisions about them

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [VisitorDocument](#visitordocument) | yes |  |

### `POST /reception/visitors/{id}/documents`

Start the upload of a document (visitor.update).

Send the file to the returned link, then call complete.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `document_type` | [DocumentType](#documenttype) | yes |  |
| `mime_type` | [DocumentMimeType](#documentmimetype) | yes |  |
| `file_size_bytes` | integer (int64), from 1, to 10485760 | yes |  |
| `replaces` | string (uuid) |  | An earlier version, usually a rejected one |

Answer `201`, Where to send the file: [DocumentUpload](#documentupload)

### `GET /reception/documents/pending`

Documents that wait for a decision, oldest first (visitor.document.review).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of documents

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [DocumentToReview](#documenttoreview) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /reception/documents/{id}/complete`

Tell that the file has been sent (visitor.update).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, Where the file is now: [DocumentStatus](#documentstatus)

### `POST /reception/documents/{id}/open`

Get a link to the file that works for one minute (visitor.document.read).

Every call is recorded in the audit log.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, The link

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `url` | string | yes |  |
| `mime_type` | [DocumentMimeType](#documentmimetype) | yes |  |
| `expires_at` | string (date-time) | yes |  |

### `POST /reception/documents/{id}/verify`

Accept a document (visitor.document.review).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Done

### `POST /reception/documents/{id}/reject`

Reject a document, also after it was accepted (visitor.document.review).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `reason` | string, at least 1 characters, up to 300 characters | yes |  |

Answer `204`, Done

### `GET /reception/visitor-policy`

Rules for registering visitors (visitor.read).

Answer `200`, The rules: [VisitorPolicy](#visitorpolicy)

### `GET /admin/restrictions`

The restriction list, the latest first (visitor.restrict).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `include_past` | query | boolean |  | Also entries that ended or were lifted |
| `visitor_id` | query | string (uuid) |  |  |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of entries

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Restriction](#restriction) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/restrictions`

Put somebody on the restriction list (visitor.restrict).

Name one visitor, or one contact of somebody who may not have visited yet. It counts at all
locations. Blocking somebody also withdraws the passes they have. The reason is shown only to
people with visitor.restrict.

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `visitor_id` | string (uuid) or null |  |  |
| `mobile` | string, up to 40 characters or null |  |  |
| `email` | string, up to 254 characters or null |  |  |
| `type` | [RestrictionType](#restrictiontype) | yes |  |
| `reason` | string, up to 300 characters | yes |  |
| `ends_at` | string (date-time) or null |  |  |

Answer `201`, On the list

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `passes_withdrawn` | integer | yes |  |

### `POST /admin/restrictions/{id}/lift`

Take an entry off the restriction list (visitor.restrict).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Done

### `DELETE /admin/visitors/{id}`

Delete the details of a visitor (visitor.delete).

Deletes the name, contacts, photograph, vehicles and identity documents for good. Past
visits stay in the reports, without saying who came. Not possible while the person is
inside (`VISITOR_INSIDE`), expected (`VISITOR_EXPECTED`) or on the restriction list
(`VISITOR_RESTRICTED`). The same happens by itself at the end of the retention period.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Done

### `GET /reception/dashboard`

Numbers for today at the caller's locations (booking.read).

People, not bookings. Today is the day at each location.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `location_id` | query | string (uuid) |  |  |

Answer `200`, Numbers: [Today](#today)

### `GET /reception/dashboard/comparison`

The last 4 weeks and the 4 weeks before, at the caller's locations (booking.read).

Both periods end at the present time of day and have the same days of the week.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `location_id` | query | string (uuid) |  |  |

Answer `200`, Numbers: [Comparison](#comparison)

### `GET /reception/bookings`

Visits at the caller's locations (booking.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `from` | query | string (date-time) |  | Visits that end after this |
| `to` | query | string (date-time) |  | Visits that start before this |
| `status` | query | [BookingStatus](#bookingstatus) |  |  |
| `location_id` | query | string (uuid) |  |  |
| `visitor_id` | query | string (uuid) |  |  |
| `needs_fallback` | query | boolean |  | Only requests whose meeting person cannot answer |
| `search` | query | string |  | Part of the name of a visitor, an organization or a meeting person, a whole mobile number or email address, or the number of a pass |
| `order` | query | `soonest`, `newest` |  |  |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of visits

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Booking](#booking) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `GET /reception/bookings/{id}`

One visit (booking.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, The visit: [BookingDetail](#bookingdetail)

### `POST /reception/bookings/{id}/approve`

Approve a visit (booking.approve.override).

For a meeting person who cannot answer. The comment is required, and says why.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [BookingAnswer](#bookinganswer)

Answer `204`, Done

### `POST /reception/bookings/{id}/reject`

Decline a visit, with a reason (booking.approve.override).

For a meeting person who cannot answer. The comment is required, and says why.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [BookingAnswer](#bookinganswer)

Answer `204`, Done

### `POST /reception/bookings/{id}/cancel`

Call a visit off (booking.cancel).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `reason` | string, up to 300 characters | yes | The visitor sees it |

Answer `204`, Done

### `GET /reception/bookings/{id}/passes`

Everybody on a visit with their pass (pass.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, The people of the visit, with the newest pass of each

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [PersonPass](#personpass) | yes |  |

### `POST /reception/bookings/{id}/passes`

Give one person a new pass (pass.issue).

An approval issues the passes by itself. This replaces the pass of one person: the
earlier code stops working at once, and the visitor gets a message with the new one.
A person who has already come in cannot get another pass.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `booking_visitor_id` | string (uuid) | yes |  |
| `reason` | string, up to 300 characters or null |  | Required if the person already had a pass. The visitor does not see it |

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `GET /reception/passes`

Issued passes, the latest visit first (pass.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `search` | query | string |  | Part of the number of a pass or of a visitor's name |
| `status` | query | `active`, `consumed`, `expired`, `revoked` |  |  |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, One page

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [IssuedPass](#issuedpass) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /reception/passes/{id}/revoke`

Withdraw a pass (pass.revoke).

The code stops working at once, and the visitor gets a message. The visit stays
approved.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `reason` | string, up to 300 characters | yes | The visitor does not see it |

Answer `204`, Done

### `POST /reception/passes/{id}/print`

A file to print (pass.issue).

`card` is the visitor card, with the photograph if the design has one. It needs a
checked identity document. `pass` is the same file that the visitor can open. Every
call is recorded.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `document` | `card`, `pass` | yes |  |

Answer `200`, A PDF file: a file, `application/pdf`

### `POST /reception/bookings/{id}/reschedule`

Move a visit (booking.update).

The meeting person has to agree again, also if the visit was approved.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [Reschedule](#reschedule)

Answer `204`, Done

### `POST /reception/walk-ins`

Book a registered visitor (booking.create and visitor.create).

The meeting person still has to approve the visit.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `Idempotency-Key` | header | string, at least 8 characters, up to 200 characters |  | A random value, the same when a request is repeated because its answer got lost. The repeated request then finds the booking of the first one. It works for 24 hours. |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `location_id` | string (uuid) | yes |  |
| `purpose` | string, up to 200 characters | yes |  |
| `scheduled_start` | string (date-time) or null |  | Leave it out for a visitor who is here now |
| `scheduled_end` | string (date-time) | yes |  |
| `category_id` | string (uuid) or null |  | The type of visit. It decides whether an identity document is needed |
| `companions` | list of object |  | People who come along |
| `companions[].full_name` | string, up to 120 characters | yes |  |
| `visitor_id` | string (uuid) | yes |  |
| `meeting_employee_id` | string (uuid) | yes |  |

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `GET /reception/visit-categories`

Types of visit to choose from (booking.create).

Answer `200`, Types

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [VisitCategory](#visitcategory) | yes |  |

## Organization and settings

- [`GET /admin/companies`](#get-admincompanies) Companies the caller works with, and the units around them (organization.read)
- [`POST /admin/companies`](#post-admincompanies) Add a company (organization.manage)
- [`PUT /admin/companies/{id}`](#put-admincompaniesid) Change, deactivate or activate a company (organization.manage)
- [`GET /admin/locations`](#get-adminlocations) Locations the caller works with, and the units around them (organization.read)
- [`POST /admin/locations`](#post-adminlocations) Add a location (organization.manage)
- [`PUT /admin/locations/{id}`](#put-adminlocationsid) Change, deactivate or activate a location (organization.manage)
- [`GET /admin/buildings`](#get-adminbuildings) Buildings the caller works with, and the units around them (organization.read)
- [`POST /admin/buildings`](#post-adminbuildings) Add a building (organization.manage)
- [`PUT /admin/buildings/{id}`](#put-adminbuildingsid) Change, deactivate or activate a building (organization.manage)
- [`GET /admin/floors`](#get-adminfloors) Floors the caller works with, and the units around them (organization.read)
- [`POST /admin/floors`](#post-adminfloors) Add a floor (organization.manage)
- [`PUT /admin/floors/{id}`](#put-adminfloorsid) Change, deactivate or activate a floor (organization.manage)
- [`GET /admin/departments`](#get-admindepartments) Departments the caller works with, and the units around them (organization.read)
- [`POST /admin/departments`](#post-admindepartments) Add a department (organization.manage)
- [`PUT /admin/departments/{id}`](#put-admindepartmentsid) Change, deactivate or activate a department (organization.manage)
- [`GET /admin/gates`](#get-admingates) Gates that the caller works with (organization.read)
- [`POST /admin/gates`](#post-admingates) Add a gate (gate.manage)
- [`PUT /admin/gates/{id}`](#put-admingatesid) Change, deactivate or activate a gate (gate.manage)
- [`GET /admin/visitor-categories`](#get-adminvisitor-categories) Types of visit, also those no longer offered (organization.read)
- [`POST /admin/visitor-categories`](#post-adminvisitor-categories) Add a type of visit (settings.manage)
- [`PUT /admin/visitor-categories/{id}`](#put-adminvisitor-categoriesid) Change, deactivate or activate a type of visit (settings.manage)
- [`PUT /admin/visitor-policy`](#put-adminvisitor-policy) Change the rules for visitors (settings.manage)
- [`GET /admin/booking-policy`](#get-adminbooking-policy) Rules for booking visits (settings.manage)
- [`PUT /admin/booking-policy`](#put-adminbooking-policy) Change the rules for booking visits (settings.manage)
- [`GET /admin/pass-policy`](#get-adminpass-policy) How long passes are valid (settings.manage)
- [`PUT /admin/pass-policy`](#put-adminpass-policy) Change how long passes are valid (settings.manage)
- [`GET /admin/pass-templates`](#get-adminpass-templates) Designs of passes and visitor cards (pass.template.manage)
- [`POST /admin/pass-templates`](#post-adminpass-templates) Add a design (pass.template.manage)
- [`POST /admin/pass-templates/preview`](#post-adminpass-templatespreview) Draw a card for an invented visitor (pass.template.manage)
- [`PUT /admin/pass-templates/{id}`](#put-adminpass-templatesid) Change a design (pass.template.manage)
- [`DELETE /admin/pass-templates/{id}`](#delete-adminpass-templatesid) Remove a design (pass.template.manage)

### `GET /admin/companies`

Companies the caller works with, and the units around them (organization.read).

Answer `200`, All of them, sorted by name

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Company](#company) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/companies`

Add a company (organization.manage).

Send: [CompanyFields](#companyfields)

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `PUT /admin/companies/{id}`

Change, deactivate or activate a company (organization.manage).

Send every field. A unit cannot be moved to another parent, and it cannot be
deactivated while something active depends on it (IN_USE).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [CompanyFields](#companyfields)

Answer `204`, Saved

### `GET /admin/locations`

Locations the caller works with, and the units around them (organization.read).

Answer `200`, All of them, sorted by name

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Location](#location) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/locations`

Add a location (organization.manage).

Send: [LocationFields](#locationfields)

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `PUT /admin/locations/{id}`

Change, deactivate or activate a location (organization.manage).

Send every field. A unit cannot be moved to another parent, and it cannot be
deactivated while something active depends on it (IN_USE).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [LocationFields](#locationfields)

Answer `204`, Saved

### `GET /admin/buildings`

Buildings the caller works with, and the units around them (organization.read).

Answer `200`, All of them, sorted by name

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Building](#building) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/buildings`

Add a building (organization.manage).

Send: [BuildingFields](#buildingfields)

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `PUT /admin/buildings/{id}`

Change, deactivate or activate a building (organization.manage).

Send every field. A unit cannot be moved to another parent, and it cannot be
deactivated while something active depends on it (IN_USE).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [BuildingFields](#buildingfields)

Answer `204`, Saved

### `GET /admin/floors`

Floors the caller works with, and the units around them (organization.read).

Answer `200`, All of them, sorted by level and name

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Floor](#floor) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/floors`

Add a floor (organization.manage).

Send: [FloorFields](#floorfields)

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `PUT /admin/floors/{id}`

Change, deactivate or activate a floor (organization.manage).

Send every field. A unit cannot be moved to another parent, and it cannot be
deactivated while something active depends on it (IN_USE).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [FloorFields](#floorfields)

Answer `204`, Saved

### `GET /admin/departments`

Departments the caller works with, and the units around them (organization.read).

Answer `200`, All of them, sorted by name

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Department](#department) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/departments`

Add a department (organization.manage).

Send: [DepartmentFields](#departmentfields)

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `PUT /admin/departments/{id}`

Change, deactivate or activate a department (organization.manage).

Send every field. A unit cannot be moved to another parent, and it cannot be
deactivated while something active depends on it (IN_USE).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [DepartmentFields](#departmentfields)

Answer `204`, Saved

### `GET /admin/gates`

Gates that the caller works with (organization.read).

Answer `200`, All of them, sorted by name

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Gate](#gate) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/gates`

Add a gate (gate.manage).

Send: [GateFields](#gatefields)

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `PUT /admin/gates/{id}`

Change, deactivate or activate a gate (gate.manage).

Send every field. A gate stays at its location. Nobody can scan at an inactive one.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [GateFields](#gatefields)

Answer `204`, Saved

### `GET /admin/visitor-categories`

Types of visit, also those no longer offered (organization.read).

Answer `200`, All of them, sorted by name

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [VisitorCategory](#visitorcategory) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/visitor-categories`

Add a type of visit (settings.manage).

Send: [VisitorCategoryFields](#visitorcategoryfields)

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `PUT /admin/visitor-categories/{id}`

Change, deactivate or activate a type of visit (settings.manage).

Send every field. Visits keep a type that is no longer offered.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [VisitorCategoryFields](#visitorcategoryfields)

Answer `204`, Saved

### `PUT /admin/visitor-policy`

Change the rules for visitors (settings.manage).

New retention periods apply to what is added afterwards.

Send: [VisitorPolicy](#visitorpolicy)

Answer `204`, Done

### `GET /admin/booking-policy`

Rules for booking visits (settings.manage).

Answer `200`, The rules: [BookingPolicy](#bookingpolicy)

### `PUT /admin/booking-policy`

Change the rules for booking visits (settings.manage).

A changed privacy notice becomes a new version, which visitors accept from then on.

Send: [BookingPolicy](#bookingpolicy)

Answer `204`, Done

### `GET /admin/pass-policy`

How long passes are valid (settings.manage).

Answer `200`, The rules: [PassPolicy](#passpolicy)

### `PUT /admin/pass-policy`

Change how long passes are valid (settings.manage).

Passes that exist keep their times.

Send: [PassPolicy](#passpolicy)

Answer `204`, Done

### `GET /admin/pass-templates`

Designs of passes and visitor cards (pass.template.manage).

Answer `200`, The designs, and the standard one that is used while none is the default

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [PassTemplate](#passtemplate) | yes |  |
| `standard` | [PassLayout](#passlayout) | yes |  |

### `POST /admin/pass-templates`

Add a design (pass.template.manage).

Send: [PassTemplateFields](#passtemplatefields)

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `POST /admin/pass-templates/preview`

Draw a card for an invented visitor (pass.template.manage).

Send: [PassLayout](#passlayout)

Answer `200`, The card as an image: a file, `image/svg+xml`

### `PUT /admin/pass-templates/{id}`

Change a design (pass.template.manage).

A changed layout becomes a new version. Passes keep the version they were issued with.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [PassTemplateFields](#passtemplatefields)

Answer `204`, Done

### `DELETE /admin/pass-templates/{id}`

Remove a design (pass.template.manage).

Passes that were issued with it can still be printed.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Done

## Employees and their visits

- [`GET /admin/employees`](#get-adminemployees) Employees the caller may see, sorted by name (employee.read)
- [`POST /admin/employees`](#post-adminemployees) Add an employee, and invite them if asked (employee.create)
- [`POST /admin/employees/import`](#post-adminemployeesimport) Add employees from a CSV file (employee.create)
- [`GET /admin/employees/{id}`](#get-adminemployeesid) One employee (employee.read)
- [`PUT /admin/employees/{id}`](#put-adminemployeesid) Change an employee's details (employee.update)
- [`PUT /admin/employees/{id}/status`](#put-adminemployeesidstatus) Activate, suspend or deactivate an employee (employee.suspend)
- [`POST /admin/employees/{id}/invite`](#post-adminemployeesidinvite) Invite an employee, or send a new invitation (employee.create)
- [`GET /employee/me`](#get-employeeme) The signed-in person's own employee profile
- [`GET /employee/visitors/inside`](#get-employeevisitorsinside) The caller's visitors who are inside (booking.read.own)
- [`GET /employee/bookings`](#get-employeebookings) The caller's visits, the latest first (booking.read.own)
- [`GET /employee/bookings/pending`](#get-employeebookingspending) Requests that wait for the caller's answer (booking.read.own)
- [`GET /employee/visitors/upcoming`](#get-employeevisitorsupcoming) Approved visits still to come (booking.read.own)
- [`GET /employee/bookings/{id}`](#get-employeebookingsid) One of the caller's visits (booking.read.own)
- [`POST /employee/bookings/{id}/approve`](#post-employeebookingsidapprove) Approve a visit (booking.approve.own)
- [`POST /employee/bookings/{id}/reject`](#post-employeebookingsidreject) Decline a visit, with a reason (booking.reject.own)
- [`POST /employee/bookings/{id}/cancel`](#post-employeebookingsidcancel) Call a visit off (booking.reject.own)
- [`POST /employee/bookings/{id}/reschedule`](#post-employeebookingsidreschedule) Move a visit (booking.approve.own)
- [`GET /employee/notifications`](#get-employeenotifications) What the caller was told, the latest first
- [`POST /employee/notifications/read`](#post-employeenotificationsread) Mark notifications as seen
- [`POST /employee/invitations`](#post-employeeinvitations) Invite a visitor (booking.create and booking.approve.own)

### `GET /admin/employees`

Employees the caller may see, sorted by name (employee.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `search` | query | string |  | Part of a name, email address or mobile number, or a whole employee code |
| `status` | query | [EmployeeStatus](#employeestatus) |  |  |
| `company_id` | query | string (uuid) |  |  |
| `department_id` | query | string (uuid) |  |  |
| `location_id` | query | string (uuid) |  |  |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of employees

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Employee](#employee) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/employees`

Add an employee, and invite them if asked (employee.create).

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `company_id` | string (uuid) | yes |  |
| `department_id` | string (uuid) or null |  |  |
| `location_ids` | list of string (uuid) |  | The first is the main workplace |
| `employee_code` | string, up to 40 characters or null |  |  |
| `full_name` | string, up to 120 characters | yes |  |
| `designation` | string, up to 120 characters or null |  |  |
| `work_email` | string or null |  |  |
| `work_mobile` | string or null |  | Numbers without a country code are read as local ones |
| `accepts_visitors` | boolean | yes | Whether visitors can ask to meet this person |
| `invite` | boolean |  | Also send an invitation |

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `POST /admin/employees/import`

Add employees from a CSV file (employee.create).

UTF-8, up to 1 MB and 1,000 people. The first line names the columns: full_name,
and any of employee_code, designation, work_email, work_mobile, company, department,
locations and accepts_visitors (yes or no). Units are given by name or code. Several
locations are separated by semicolons, the main one first.

All people are added, or none if there is anything to correct. Existing employees are
never changed.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `check` | query | boolean |  | Only report what would happen |
| `invite` | query | boolean |  | Also send invitations |

Send: a file, `text/csv`

Answer `200`, The report. `saved` says whether the people were added: [ImportReport](#importreport)

### `GET /admin/employees/{id}`

One employee (employee.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, The employee: [Employee](#employee)

### `PUT /admin/employees/{id}`

Change an employee's details (employee.update).

Send every field. If the address that the person signs in with changes, they are
signed out and use the new one from then on.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [EmployeeFields](#employeefields)

Answer `204`, Saved

### `PUT /admin/employees/{id}/status`

Activate, suspend or deactivate an employee (employee.suspend).

Anyone who is not active is signed out at once, and cannot sign in, be chosen by
visitors or approve a visit.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `status` | [EmployeeStatus](#employeestatus) | yes |  |

Answer `204`, Saved

### `POST /admin/employees/{id}/invite`

Invite an employee, or send a new invitation (employee.create).

Goes to the work email address, or to the mobile number if there is none. The person
signs in with whichever was used. A new invitation replaces the earlier one.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, On its way

### `GET /employee/me`

The signed-in person's own employee profile.

Answer `200`, The employee: [Employee](#employee)

### `GET /employee/visitors/inside`

The caller's visitors who are inside (booking.read.own).

Answer `200`, Visitors inside

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [InsideVisitor](#insidevisitor) | yes |  |

### `GET /employee/bookings`

The caller's visits, the latest first (booking.read.own).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of visits

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Booking](#booking) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `GET /employee/bookings/pending`

Requests that wait for the caller's answer (booking.read.own).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of requests, the soonest visit first

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Booking](#booking) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `GET /employee/visitors/upcoming`

Approved visits still to come (booking.read.own).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of visits, the soonest first

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Booking](#booking) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `GET /employee/bookings/{id}`

One of the caller's visits (booking.read.own).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, The visit: [BookingDetail](#bookingdetail)

### `POST /employee/bookings/{id}/approve`

Approve a visit (booking.approve.own).

Only the meeting person can answer here.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [BookingAnswer](#bookinganswer)

Answer `204`, Done

### `POST /employee/bookings/{id}/reject`

Decline a visit, with a reason (booking.reject.own).

Only the meeting person can answer here.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [BookingAnswer](#bookinganswer)

Answer `204`, Done

### `POST /employee/bookings/{id}/cancel`

Call a visit off (booking.reject.own).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `reason` | string, up to 300 characters | yes | The visitor sees it |

Answer `204`, Done

### `POST /employee/bookings/{id}/reschedule`

Move a visit (booking.approve.own).

The visit is approved at the new time.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send: [Reschedule](#reschedule)

Answer `204`, Done

### `GET /employee/notifications`

What the caller was told, the latest first.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of notifications

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Notification](#notification) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |
| `unread` | integer | yes | How many on all pages the caller has not seen |

### `POST /employee/notifications/read`

Mark notifications as seen.

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `until` | string (date-time) | yes | When the newest one that was shown came in |

Answer `204`, Done

### `POST /employee/invitations`

Invite a visitor (booking.create and booking.approve.own).

The visit is approved at once. The visitor gets a link to send an identity document.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `Idempotency-Key` | header | string, at least 8 characters, up to 200 characters |  | A random value, the same when a request is repeated because its answer got lost. The repeated request then finds the booking of the first one. It works for 24 hours. |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `location_id` | string (uuid) | yes |  |
| `purpose` | string, up to 200 characters | yes |  |
| `scheduled_start` | string (date-time) | yes |  |
| `scheduled_end` | string (date-time) | yes |  |
| `category_id` | string (uuid) or null |  | The type of visit. It decides whether an identity document is needed |
| `companions` | list of object |  | People who come along |
| `companions[].full_name` | string, up to 120 characters | yes |  |
| `visitor` | [VisitorFields](#visitorfields) | yes |  |

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

## Roles, accounts and company sign-in

- [`GET /admin/permissions`](#get-adminpermissions) The permission catalogue (role.read)
- [`GET /admin/company-sign-in`](#get-admincompany-sign-in) How people sign in with company accounts (sign_in.manage)
- [`PUT /admin/company-sign-in`](#put-admincompany-sign-in) Let people sign in with company accounts (sign_in.manage)
- [`DELETE /admin/company-sign-in`](#delete-admincompany-sign-in) Stop sign-in with company accounts (sign_in.manage)
- [`GET /admin/roles`](#get-adminroles) Roles (role.read)
- [`POST /admin/roles`](#post-adminroles) Create a role (role.manage)
- [`PUT /admin/roles/{id}`](#put-adminrolesid) Replace a custom role (role.manage)
- [`DELETE /admin/roles/{id}`](#delete-adminrolesid) Delete an unused custom role (role.manage)
- [`GET /admin/users`](#get-adminusers) Accounts (user.read)
- [`GET /admin/users/{id}`](#get-adminusersid) One account with its roles and where each applies (user.read)
- [`PUT /admin/users/{id}/roles`](#put-adminusersidroles) Replace an account's roles and sign it out (role.manage)
- [`POST /admin/users/{id}/suspend`](#post-adminusersidsuspend) Block an account and end its sessions (user.manage)
- [`POST /admin/users/{id}/reactivate`](#post-adminusersidreactivate) Lift a suspension (user.manage)
- [`POST /admin/users/{id}/sign-out`](#post-adminusersidsign-out) End an account's sessions (user.manage)
- [`POST /admin/users/{id}/mfa/reset`](#post-adminusersidmfareset) Remove a lost second factor (user.manage)
- [`POST /admin/users/{id}/company-account/forget`](#post-adminusersidcompany-accountforget) Let a person connect another company account (user.manage)

### `GET /admin/permissions`

The permission catalogue (role.read).

Answer `200`, Every permission

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of object | yes |  |
| `items[].key` | string | yes |  |
| `items[].description` | string | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `GET /admin/company-sign-in`

How people sign in with company accounts (sign_in.manage).

Answer `200`, The settings

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `current` | [CompanySignIn](#companysignin) or null | yes |  |
| `return_urls` | list of string (uri) | yes | Addresses to register with the provider |

### `PUT /admin/company-sign-in`

Let people sign in with company accounts (sign_in.manage).

The secret can be left empty if nothing else changes. No answer ever holds it.

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `provider` | [CompanyProvider](#companyprovider) | yes |  |
| `directory` | string | yes | The ID of a Microsoft directory or the domain of a Google Workspace |
| `client_id` | string | yes |  |
| `client_secret` | string |  |  |

Answer `204`, Done

### `DELETE /admin/company-sign-in`

Stop sign-in with company accounts (sign_in.manage).

Answer `204`, Removed. Passwords work as before

### `GET /admin/roles`

Roles (role.read).

Answer `200`, Built-in and custom roles

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Role](#role) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/roles`

Create a role (role.manage).

It can only hold permissions that the caller holds organization-wide.

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 80 characters | yes |  |
| `description` | string, up to 500 characters |  |  |
| `requires_mfa` | boolean |  |  |
| `permissions` | list of string | yes |  |

Answer `201`, Created

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `PUT /admin/roles/{id}`

Replace a custom role (role.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 80 characters | yes |  |
| `description` | string, up to 500 characters |  |  |
| `requires_mfa` | boolean |  |  |
| `permissions` | list of string | yes |  |

Answer `204`, Saved

### `DELETE /admin/roles/{id}`

Delete an unused custom role (role.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Deleted

### `GET /admin/users`

Accounts (user.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `search` | query | string |  |  |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of accounts

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [User](#user) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `GET /admin/users/{id}`

One account with its roles and where each applies (user.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, The account

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `display_name` | string | yes |  |
| `status` | `invited`, `active`, `suspended` | yes |  |
| `employee_id` | string (uuid) or null | yes |  |
| `has_mfa` | boolean | yes |  |
| `has_company_account` | boolean | yes | Has signed in with a company account |
| `roles` | list of object | yes |  |
| `roles[].role_id` | string (uuid) | yes |  |
| `roles[].key` | string | yes |  |
| `roles[].name` | string | yes |  |
| `roles[].tenant_wide` | boolean | yes |  |
| `roles[].scopes` | list of [Scope](#scope) | yes |  |

### `PUT /admin/users/{id}/roles`

Replace an account's roles and sign it out (role.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `roles` | list of object | yes |  |
| `roles[].role_id` | string (uuid) | yes |  |
| `roles[].tenant_wide` | boolean | yes |  |
| `roles[].scopes` | list of [Scope](#scope) |  |  |

Answer `204`, Saved

### `POST /admin/users/{id}/suspend`

Block an account and end its sessions (user.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Suspended

### `POST /admin/users/{id}/reactivate`

Lift a suspension (user.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Reactivated

### `POST /admin/users/{id}/sign-out`

End an account's sessions (user.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Signed out

### `POST /admin/users/{id}/mfa/reset`

Remove a lost second factor (user.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Removed

### `POST /admin/users/{id}/company-account/forget`

Let a person connect another company account (user.manage).

The next company account that signs in with the person's work email belongs to them.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Forgotten and signed out

## The gate

- [`GET /gate/gates`](#get-gategates) Gates where the caller works (gate.scan or device.manage)
- [`POST /gate/scan/validate`](#post-gatescanvalidate) Show what a pass is good for (gate.scan)
- [`POST /gate/entry/authorize`](#post-gateentryauthorize) Let somebody in (gate.entry.authorize)
- [`POST /gate/exit/authorize`](#post-gateexitauthorize) Let somebody out (gate.exit.authorize)
- [`POST /gate/manual-exception`](#post-gatemanual-exception) Let somebody through without a scan (gate.exception.authorize or visitor.manual_checkout)
- [`GET /gate/current-inside`](#get-gatecurrent-inside) Everybody inside at the caller's locations (gate.event.read)
- [`GET /gate/emergency-register`](#get-gateemergency-register) Everybody inside, by location (emergency.read)
- [`GET /gate/emergency-alerts`](#get-gateemergency-alerts) The latest alerts at the caller's locations, the newest first (emergency.read)
- [`POST /gate/emergency-alerts`](#post-gateemergency-alerts) Tell everybody at a location what to do (emergency.alert)
- [`GET /gate/events`](#get-gateevents) What happened at the caller's gates, the latest first (gate.event.read)

### `GET /gate/gates`

Gates where the caller works (gate.scan or device.manage).

allowed says whether the device in use may scan at a gate. A device is registered with
/gate/devices/register and approved by a supervisor.

Answer `200`, Gates

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `device_status` | `pending`, `active`, `revoked`, `null` or null | yes |  |
| `items` | list of [Station](#station) | yes |  |

### `POST /gate/scan/validate`

Show what a pass is good for (gate.scan).

This is a preview and lets nobody through. The caller compares the person with the photo and
then authorizes the entry or the exit, which checks everything again.

A refused pass is an answer, not an error. pass_number stands in for a code that cannot be
scanned, and needs gate.exception.authorize to come in or visitor.manual_checkout to leave.

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `gate_id` | string (uuid) | yes |  |
| `direction` | [Direction](#direction) | yes |  |
| `qr_token` | string, up to 1000 characters |  | The token, or the whole address in the code |
| `pass_number` | string, up to 40 characters |  |  |

Answer `200`, What the pass is good for: [ScanPreview](#scanpreview)

### `POST /gate/entry/authorize`

Let somebody in (gate.entry.authorize).

Uses the pass and opens the visit, both or neither. Of several requests for one pass at the
same moment, one succeeds. A refusal is a 409 with the reason_code of the preview as its code.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `Idempotency-Key` | header | string, at least 8 characters, up to 200 characters | yes | A random value for each confirmation, the same when the request is repeated because its answer got lost. The repeated request then gets the first answer. |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `gate_id` | string (uuid) | yes |  |
| `qr_token` | string, up to 1000 characters | yes |  |

Answer `200`, The person may come in: [Passage](#passage)

### `POST /gate/exit/authorize`

Let somebody out (gate.exit.authorize).

Ends the visit. The pass stays good for this after its time is over. A person who has already
left gets a 409 with the code ALREADY_CHECKED_OUT.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `Idempotency-Key` | header | string, at least 8 characters, up to 200 characters | yes | A random value for each confirmation, the same when the request is repeated because its answer got lost. The repeated request then gets the first answer. |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `gate_id` | string (uuid) | yes |  |
| `qr_token` | string, up to 1000 characters | yes |  |

Answer `200`, The person has left: [Passage](#passage)

### `POST /gate/manual-exception`

Let somebody through without a scan (gate.exception.authorize or visitor.manual_checkout).

An exception stands in for the scan and for no other check. To come in, name the pass; this
needs gate.exception.authorize and a registered device. To leave, name the pass or the visit;
this needs visitor.manual_checkout. Naming the visit needs no device, for somebody who left
without being seen.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `Idempotency-Key` | header | string, at least 8 characters, up to 200 characters | yes | A random value for each confirmation, the same when the request is repeated because its answer got lost. The repeated request then gets the first answer. |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `gate_id` | string (uuid) | yes |  |
| `direction` | [Direction](#direction) | yes |  |
| `pass_number` | string, up to 40 characters |  |  |
| `visit_id` | string (uuid) |  |  |
| `reason` | string, up to 300 characters | yes |  |

Answer `200`, Recorded: [Passage](#passage)

### `GET /gate/current-inside`

Everybody inside at the caller's locations (gate.event.read).

Never shortened. Somebody who works at one gate sees its whole location.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `location_id` | query | string (uuid) |  |  |

Answer `200`, Visitors inside

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [InsideVisitor](#insidevisitor) | yes |  |

### `GET /gate/emergency-register`

Everybody inside, by location (emergency.read).

Locations where nobody is inside are listed too. Keep generated_at in sight wherever the
register is shown or printed. Opening it is recorded in the audit log.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `location_id` | query | string (uuid) |  |  |

Answer `200`, The register: [EmergencyRegister](#emergencyregister)

### `GET /gate/emergency-alerts`

The latest alerts at the caller's locations, the newest first (emergency.read).

Answer `200`, Alerts

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [EmergencyAlert](#emergencyalert) | yes |  |

### `POST /gate/emergency-alerts`

Tell everybody at a location what to do (emergency.alert).

Goes to everybody who works at the location or may open its emergency register, to everybody
with a visitor there, and to the visitors inside. People get it in the app, by email and by
text message, as far as they can be reached that way. It adds to a fire alarm and to calling
for help, and replaces neither. A repeated request with the same key sends nothing again.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `Idempotency-Key` | header | string, at least 8 characters, up to 200 characters | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `location_id` | string (uuid) | yes |  |
| `kind` | [AlertKind](#alertkind) | yes |  |
| `message` | string, up to 300 characters | yes | What to do. It shows on locked phones and names no visitor |

Answer `201`, The messages are on their way

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `staff` | integer (int32) | yes | How many employees and other staff it is for |
| `visitors` | integer (int32) | yes | How many visitors it is for |
| `at` | string (date-time) | yes |  |

### `GET /gate/events`

What happened at the caller's gates, the latest first (gate.event.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `gate_id` | query | string (uuid) |  |  |
| `type` | query | [GateEventType](#gateeventtype) |  |  |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of events

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [GateEvent](#gateevent) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

## Gate devices

- [`GET /gate/devices`](#get-gatedevices) Devices at the caller's locations (device.manage)
- [`POST /gate/devices/register`](#post-gatedevicesregister) Ask for approval of the device in use (device.register)
- [`POST /gate/devices/{id}/approve`](#post-gatedevicesidapprove) Approve a device, or change its gates (device.manage)
- [`POST /gate/devices/{id}/revoke`](#post-gatedevicesidrevoke) Revoke a device and end its sessions (device.manage)

### `GET /gate/devices`

Devices at the caller's locations (device.manage).

Answer `200`, Devices

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Device](#device) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /gate/devices/register`

Ask for approval of the device in use (device.register).

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 80 characters | yes |  |
| `platform` | `ios`, `android`, `web` | yes |  |
| `location_id` | string (uuid) | yes |  |

Answer `201`, Waiting for approval. The token is shown once; send it at each sign-in. A browser gets it as a cookie instead, and device_token is empty

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `status` | `pending` | yes |  |
| `device_token` | string or null | yes |  |

### `POST /gate/devices/{id}/approve`

Approve a device, or change its gates (device.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `gate_ids` | list of string (uuid) | yes |  |

Answer `204`, Approved

### `POST /gate/devices/{id}/revoke`

Revoke a device and end its sessions (device.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `204`, Revoked

## Messages

- [`GET /admin/messages`](#get-adminmessages) What became of messages, the latest first (settings.manage)
- [`POST /admin/messages/{messageID}/retry`](#post-adminmessagesmessageidretry) Try a failed message again (settings.manage)
- [`GET /admin/message-wordings`](#get-adminmessage-wordings) What messages about visits say (settings.manage)
- [`PUT /admin/message-wordings/{key}/{channel}`](#put-adminmessage-wordingskeychannel) Change the text of a message (settings.manage)
- [`DELETE /admin/message-wordings/{key}/{channel}`](#delete-adminmessage-wordingskeychannel) Go back to the usual text (settings.manage)

### `GET /admin/messages`

What became of messages, the latest first (settings.manage).

Says what kind of message it was and not to whom it went or what it said. dropped means that
there was nothing to send any more, for example because a request was answered meanwhile.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `state` | query | [MessageState](#messagestate) |  |  |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of messages

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [Message](#message) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/messages/{messageID}/retry`

Try a failed message again (settings.manage).

Codes and password links cannot be sent again, because their secret is erased. MESSAGE_TOO_LATE
and MESSAGE_NOT_FAILED say that there is nothing to try.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `messageID` | path | string (uuid) | yes |  |

Answer `204`, The message is tried again

### `GET /admin/message-wordings`

What messages about visits say (settings.manage).

Answer `200`, Every message, in the order in which a visit goes

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [MessageWording](#messagewording) | yes |  |

### `PUT /admin/message-wordings/{key}/{channel}`

Change the text of a message (settings.manage).

A placeholder is a name in braces. GatePass always adds the time, the place and the links.
A text message has no subject and takes up to 300 characters.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `key` | path | string | yes |  |
| `channel` | path | `email`, `sms` | yes |  |

Send: [MessageText](#messagetext)

Answer `204`, Changed

### `DELETE /admin/message-wordings/{key}/{channel}`

Go back to the usual text (settings.manage).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `key` | path | string | yes |  |
| `channel` | path | `email`, `sms` | yes |  |

Answer `204`, Reset

## Reports

- [`GET /admin/reports`](#get-adminreports) The reports that the caller may read (report.read)
- [`GET /admin/reports/{report}`](#get-adminreportsreport) A part of a report, for the places that the caller's roles cover (report.read)
- [`POST /admin/reports/{report}/export`](#post-adminreportsreportexport) A whole report as a file (report.export)

### `GET /admin/reports`

The reports that the caller may read (report.read).

Answer `200`, Reports

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [ReportInfo](#reportinfo) | yes |  |
| `max_days` | integer | yes | The longest period of a report |

### `GET /admin/reports/{report}`

A part of a report, for the places that the caller's roles cover (report.read).

The audit report needs audit.read as well, both for the whole organization. A filter that
the report does not support is an error.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `report` | path | [ReportKey](#reportkey) | yes |  |
| `from` | query | string (date) |  | The first day, as the clocks at each location count. Needed if the report is dated. |
| `to` | query | string (date) |  | The last day. It counts too |
| `location_id` | query | string (uuid) |  |  |
| `department_id` | query | string (uuid) |  |  |
| `employee_id` | query | string (uuid) |  |  |
| `visitor_id` | query | string (uuid) |  |  |
| `gate_id` | query | string (uuid) |  |  |
| `offset` | query | integer, from 0, to 10000 |  | How many rows to skip |

Answer `200`, Up to 100 rows: [Report](#report)

### `POST /admin/reports/{report}/export`

A whole report as a file (report.export).

The file is made for this answer and not kept. Every export is in the audit log with its
filters and number of rows. A file holds up to 10,000 rows, a PDF up to 1,000; beyond
that the answer is REPORT_TOO_LARGE. A person can export 20 times an hour.

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `report` | path | [ReportKey](#reportkey) | yes |  |
| `from` | query | string (date) |  | The first day, as the clocks at each location count. Needed if the report is dated. |
| `to` | query | string (date) |  | The last day. It counts too |
| `location_id` | query | string (uuid) |  |  |
| `department_id` | query | string (uuid) |  |  |
| `employee_id` | query | string (uuid) |  |  |
| `visitor_id` | query | string (uuid) |  |  |
| `gate_id` | query | string (uuid) |  |  |

Send

| Field | Value | Required | Meaning |
| --- | --- | --- | --- |
| `format` | `csv`, `xlsx`, `pdf` | yes |  |

Answer `200`, The file: a file, `text/csv`

Answer `200`, The file: a file, `application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`

Answer `200`, The file: a file, `application/pdf`

## Plan and copies of the data

- [`GET /admin/subscription`](#get-adminsubscription) The plan of the organization and what is used of it (billing.manage)
- [`GET /admin/data-exports`](#get-admindata-exports) Copies of all records, newest first (tenant.export)
- [`POST /admin/data-exports`](#post-admindata-exports) Prepare a copy of all records (tenant.export)
- [`POST /admin/data-exports/{id}/link`](#post-admindata-exportsidlink) Get a link that starts one download (tenant.export)

### `GET /admin/subscription`

The plan of the organization and what is used of it (billing.manage).

After grace_until the state is ended. Then nobody can book visits or add employees,
locations, gates or operators (403 SUBSCRIPTION_ENDED). Everything else goes on:
people come in with the passes they have and leave, and records can be read and exported.
What goes beyond a firm limit answers 409 PLAN_LIMIT_REACHED, and a feature that is
not included 403 NOT_IN_PLAN.

Answer `200`, The subscription: [Subscription](#subscription)

### `GET /admin/data-exports`

Copies of all records, newest first (tenant.export).

Answer `200`, The last 20

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [DataExport](#dataexport) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

### `POST /admin/data-exports`

Prepare a copy of all records (tenant.export).

A worker writes a ZIP with one CSV file for each kind of record, without identity
documents and photographs. The other administrators are told. An organization can
ask three times a day, also after its subscription has ended.

Answer `202`, It is being prepared

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |

### `POST /admin/data-exports/{id}/link`

Get a link that starts one download (tenant.export).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `id` | path | string (uuid) | yes |  |

Answer `200`, The link works for a minute

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `url` | string | yes |  |

## Audit log

- [`GET /admin/audit-logs`](#get-adminaudit-logs) Audit log, newest first (audit.read)

### `GET /admin/audit-logs`

Audit log, newest first (audit.read).

| Parameter | In | Value | Required | Meaning |
| --- | --- | --- | --- | --- |
| `action` | query | string |  |  |
| `actor_user_id` | query | string (uuid) |  |  |
| `resource_type` | query | string |  | What was acted on, such as visitor or role |
| `resource_id` | query | string (uuid) |  |  |
| `from` | query | string (date-time) |  |  |
| `to` | query | string (date-time) |  | Entries before this |
| `cursor` | query | string |  | next_cursor of the previous page |

Answer `200`, A page of entries

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `items` | list of [AuditEntry](#auditentry) | yes |  |
| `next_cursor` | [NextCursor](#nextcursor) | yes |  |

## Mobile apps

- [`POST /app-failures`](#post-app-failures) Tell what made a mobile app fail

### `POST /app-failures`

Tell what made a mobile app fail. **No sign-in needed.**

A report has no message, because messages can quote what somebody has typed or seen.
Outdated apps can report as well. All other operations answer 426 `APP_OUTDATED` to a
version in the header `X-GatePass-App`, such as `security_mobile/1.4.0`, that must not
be used any more.

Send: [AppFailure](#appfailure)

Answer `204`, Written down

## Errors

An error looks like this. `code` stays the same and is safe to compare; `message` is for people and may change.

```json
{
  "error": {
    "code": "INVALID_REQUEST",
    "message": "Some details need to be corrected.",
    "request_id": "…",
    "fields": {
      "name": "This cannot be empty."
    }
  }
}
```

A pass that the gate refuses gives `409` with a [ScanReason](#scanreason) as its code.

| Code | Status | What people read |
| --- | --- | --- |
| `MALFORMED_REQUEST` | 400 | The Idempotency-Key must have 8 to 200 characters.<br>Send an Idempotency-Key of 8 to 200 characters.<br>The request body is not valid. |
| `INVALID_CREDENTIALS` | 401 | The details do not match an account, or the account is temporarily locked. |
| `UNAUTHENTICATED` | 401 | Sign in to continue. |
| `BOOKING_DISABLED` | 403 | This organization does not take bookings online. Ask at reception. |
| `BOOKING_NOT_POSSIBLE` | 403 | This visit cannot be booked online. Please call the organization. |
| `DEVICE_NOT_AT_GATE` | 403 | This device may not scan at this gate. |
| `DEVICE_NOT_REGISTERED` | 403 | This device is not registered for scanning. |
| `DEVICE_PENDING` | 403 | This device is waiting for approval. |
| `EXCEEDS_OWN_PERMISSIONS` | 403 | This person's account has permissions that you do not hold yourself. Ask an administrator.<br>You can only give permissions that you hold yourself.<br>This needs permissions that you do not hold yourself. |
| `FORBIDDEN` | 403 | You do not have permission to do this.<br>Only the employee app gets push messages. |
| `MFA_REQUIRED` | 403 | Complete two-step verification to continue. |
| `NO_ACCOUNT` | 403 | Your company account does not open an account here. Ask your administrator. |
| `NOT_IN_PLAN` | 403 | Your organization's plan does not include this. An administrator can ask for a larger plan. |
| `SUBSCRIPTION_ENDED` | 403 | Your organization's GatePass subscription has ended, so nothing new can be added. Records stay available, and people with a pass can still come in and leave. Ask an administrator to renew it. |
| `NO_COMPANY_SIGN_IN` | 404 | This organization does not sign in with company accounts. Use your password. |
| `NOT_FOUND` | 404 | The requested item was not found. |
| `TENANT_NOT_FOUND` | 404 | This organization was not found. |
| `METHOD_NOT_ALLOWED` | 405 | This address does not support that method. |
| `ALREADY_ANSWERED` | 409 | Somebody has already answered this request. |
| `ALREADY_JOINED` | 409 | This person already has an account. |
| `ALREADY_REVIEWED` | 409 | This document has already been reviewed. |
| `BOOKING_CHANGED` | 409 | This visit has changed since you opened it. Look at it again before you answer. |
| `BOOKING_CLOSED` | 409 | This visit was cancelled or has expired, so it cannot be changed any more.<br>This visit is over, so it needs no pass any more. |
| `BOOKING_EXPIRED` | 409 | The time to answer this request has run out. Ask the visitor to book again. |
| `BOOKING_NOT_APPROVED` | 409 | Only an approved visit has passes. |
| `DOCUMENT_DELETED` | 409 | This file has been deleted. |
| `DOCUMENT_NOT_READY` | 409 | This file has not passed its safety check, so it cannot be opened or reviewed. |
| `DOCUMENT_REPLACED` | 409 | A newer version of this document has arrived. Review that one.<br>Somebody else is uploading a newer version of this document. |
| `EXPORT_NOT_READY` | 409 | This copy is not available. Prepare a new one. |
| `EXPORT_PENDING` | 409 | A copy is already being prepared. |
| `GATE_CLOSED` | 409 | This gate is not in use. |
| `GATE_DIRECTION` | 409 | This gate does not work in that direction. |
| `HOST_INACTIVE` | 409 | The person to meet is no longer active, so they cannot answer. |
| `IDENTITY_REQUIRED` | 409 | Check the identity document of this person before you print the card. |
| `IN_USE` | 409 | Something still depends on it. |
| `INVALID_STATE` | 409 | The device is not in a state that allows this.<br>Activate this person first.<br>The account is not in a state that allows this. |
| `MESSAGE_NOT_FAILED` | 409 | Only a message that could not be sent can be tried again. |
| `MESSAGE_TOO_LATE` | 409 | This message no longer makes sense, so it is not sent again. |
| `MFA_ALREADY_SET_UP` | 409 | Two-step verification is already set up. Ask an administrator to reset it. |
| `MFA_NOT_SET_UP` | 409 | Set up two-step verification first. |
| `OWN_ACCOUNT` | 409 | You cannot do this to your own account. Ask another administrator. |
| `PASS_NOT_ACTIVE` | 409 | This pass is no longer valid. |
| `PLAN_LIMIT_REACHED` | 409 | Your plan includes … …. Deactivate some that are no longer needed, or ask for a larger plan. |
| `REPORT_TOO_LARGE` | 409 | This report has … rows, and a file of this kind holds up to …. Choose fewer days or a filter. |
| `ROLE_IN_USE` | 409 | This role is still assigned to users. Remove it from them first. |
| `SYSTEM_ROLE` | 409 | Built-in roles cannot be changed. Create a new role instead. |
| `TOO_MANY_TEMPLATES` | 409 | There can be at most … designs. Delete one first. |
| `UPLOAD_MISSING` | 409 | The file did not arrive. Upload it again. |
| `VISIT_STARTED` | 409 | The visitor has already arrived, so the visit cannot be changed.<br>This person has already come in. Each person can enter once for a visit. |
| `VISITOR_EXPECTED` | 409 | This person has a visit ahead. Cancel it first. |
| `VISITOR_INSIDE` | 409 | This person is inside. Delete their details after they have left. |
| `VISITOR_RESTRICTED` | 409 | Somebody on this visit is on the restriction list, so the visit is not possible.<br>This person is on the restriction list, so they cannot get a pass.<br>This person is on the restriction list. Take them off it first. |
| `REQUEST_TOO_LARGE` | 413 | The file is larger than 1 MB. Split it into smaller files.<br>The request is too large.<br>The photo is larger than 2 MB. |
| `UNSUPPORTED_MEDIA_TYPE` | 415 | Send a CSV file.<br>Send a JPEG photo. |
| `COMPANY_SIGN_IN_FAILED` | 422 | The sign-in with your company account was not completed. Start again. |
| `CONTACT_NOT_VERIFIED` | 422 | Verify your mobile number or email again. |
| `IDEMPOTENCY_KEY_REUSED` | 422 | This key was used for another request. |
| `INVALID_CODE` | 422 | The code is wrong or was already used. Enter the current code from your authenticator app.<br>The code is wrong or has expired. Check it, or request a new one. |
| `INVALID_LINK` | 422 | This link has expired or was already used. Request a new one. |
| `INVALID_PHOTO` | 422 | Send a JPEG photo of at most 2048 by 2048 pixels. |
| `INVALID_REQUEST` | 422 | Some details need to be corrected. `fields` says which. |
| `WRONG_FILE` | 422 | This is not a complete PDF, JPEG or PNG file. Choose another file. |
| `APP_OUTDATED` | 426 | This version of the app is too old. Update it to go on. |
| `RATE_LIMITED` | 429 | Too many attempts. Wait a few minutes and try again. |
| `TOO_MANY_DOCUMENTS` | 429 | You have uploaded too many files. Verify your contact again to continue.<br>You have uploaded too many files today. Bring your document to reception. |
| `INTERNAL` | 500 | Something went wrong on our side. Try again. |
| `COMPANY_SIGN_IN_SETUP` | 502 | Your company's sign-in service does not accept GatePass. Ask your administrator to check the settings. |
| `COMPANY_SIGN_IN_UNAVAILABLE` | 503 | Your company's sign-in service cannot be reached now. Try again, or use your password. |
| `NOT_READY` | 503 | The service is starting or cannot reach its database. |

## Shared structures

### AppFailure

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `app` | `employee_mobile`, `security_mobile` | yes |  |
| `version` | string | yes | For example `1.4.0`. |
| `os` | `ios`, `android`, `web` | yes |  |
| `os_version` | string | yes | For example `17.5`. |
| `error` | string | yes | The name of the error. For example `TypeError`. |
| `fatal` | boolean | yes | The app closed |
| `frames` | list of string | yes | Functions and their places in the code, the innermost first |

### NextCursor

string or null

### UnitStatus

`active`, `inactive`

### Address

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `line1` | string or null |  |  |
| `line2` | string or null |  |  |
| `city` | string or null |  |  |
| `state` | string or null |  |  |
| `postal_code` | string or null |  |  |

### CompanyFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 120 characters | yes |  |
| `legal_name` | string, up to 200 characters or null |  |  |
| `status` | [UnitStatus](#unitstatus) |  |  |

### Company

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string, up to 120 characters | yes |  |
| `legal_name` | string, up to 200 characters or null | yes |  |
| `status` | [UnitStatus](#unitstatus) | yes |  |

### LocationFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 120 characters | yes |  |
| `company_id` | string (uuid) | yes |  |
| `code` | string, up to 32 characters or null |  |  |
| `timezone` | string | yes | IANA name, such as Asia/Kolkata |
| `address` | [Address](#address) |  |  |
| `status` | [UnitStatus](#unitstatus) |  |  |

### Location

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string, up to 120 characters | yes |  |
| `company_id` | string (uuid) | yes |  |
| `code` | string, up to 32 characters or null | yes |  |
| `timezone` | string | yes | IANA name, such as Asia/Kolkata |
| `address` | [Address](#address) | yes |  |
| `status` | [UnitStatus](#unitstatus) | yes |  |

### BuildingFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 120 characters | yes |  |
| `location_id` | string (uuid) | yes |  |
| `status` | [UnitStatus](#unitstatus) |  |  |

### Building

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string, up to 120 characters | yes |  |
| `location_id` | string (uuid) | yes |  |
| `status` | [UnitStatus](#unitstatus) | yes |  |

### FloorFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 120 characters | yes |  |
| `building_id` | string (uuid) | yes |  |
| `level` | integer, from -20, to 200 | yes | The ground floor is 0 |
| `status` | [UnitStatus](#unitstatus) |  |  |

### Floor

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string, up to 120 characters | yes |  |
| `building_id` | string (uuid) | yes |  |
| `level` | integer, from -20, to 200 | yes | The ground floor is 0 |
| `status` | [UnitStatus](#unitstatus) | yes |  |

### DepartmentFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 120 characters | yes |  |
| `company_id` | string (uuid) | yes |  |
| `code` | string, up to 32 characters or null |  |  |
| `status` | [UnitStatus](#unitstatus) |  |  |

### Department

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string, up to 120 characters | yes |  |
| `company_id` | string (uuid) | yes |  |
| `code` | string, up to 32 characters or null | yes |  |
| `status` | [UnitStatus](#unitstatus) | yes |  |

### GateFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 120 characters | yes |  |
| `location_id` | string (uuid) | yes |  |
| `gate_type` | `entry`, `exit`, `both` | yes |  |
| `status` | [UnitStatus](#unitstatus) |  |  |

### Gate

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string, up to 120 characters | yes |  |
| `location_id` | string (uuid) | yes |  |
| `gate_type` | `entry`, `exit`, `both` | yes |  |
| `status` | [UnitStatus](#unitstatus) | yes |  |

### VisitorCategoryFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 120 characters | yes |  |
| `requires_document` | boolean | yes | Whether visitors need an identity document |
| `status` | [UnitStatus](#unitstatus) |  |  |

### VisitorCategory

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string, up to 120 characters | yes |  |
| `requires_document` | boolean | yes | Whether visitors need an identity document |
| `status` | [UnitStatus](#unitstatus) | yes |  |

### EmployeeStatus

`active`, `inactive`, `suspended`

### EmployeeFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `company_id` | string (uuid) | yes |  |
| `department_id` | string (uuid) or null |  |  |
| `location_ids` | list of string (uuid) |  | The first is the main workplace |
| `employee_code` | string, up to 40 characters or null |  |  |
| `full_name` | string, up to 120 characters | yes |  |
| `designation` | string, up to 120 characters or null |  |  |
| `work_email` | string or null |  |  |
| `work_mobile` | string or null |  | Numbers without a country code are read as local ones |
| `accepts_visitors` | boolean | yes | Whether visitors can ask to meet this person |

### Employee

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `company_id` | string (uuid) | yes |  |
| `department_id` | string (uuid) or null | yes |  |
| `location_ids` | list of string (uuid) | yes | The first is the main workplace |
| `employee_code` | string, up to 40 characters or null | yes |  |
| `full_name` | string, up to 120 characters | yes |  |
| `designation` | string, up to 120 characters or null | yes |  |
| `work_email` | string or null | yes |  |
| `work_mobile` | string or null | yes | Numbers without a country code are read as local ones |
| `accepts_visitors` | boolean | yes | Whether visitors can ask to meet this person |
| `company_name` | string | yes |  |
| `department_name` | string or null | yes |  |
| `status` | [EmployeeStatus](#employeestatus) | yes |  |
| `account` | object or null | yes | Missing until the person is invited |
| `account.user_id` | string (uuid) | yes |  |
| `account.status` | `invited`, `active`, `suspended` | yes |  |
| `created_at` | string (date-time) | yes |  |

### ImportReport

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `rows` | integer | yes | People in the file |
| `saved` | boolean | yes |  |
| `problems` | list of object | yes |  |
| `problems[].row` | integer | yes | Line of the file |
| `problems[].column` | string | yes |  |
| `problems[].message` | string | yes |  |

### ReportKey

`visits`, `inside`, `walk_ins`, `late`, `missed`, `documents`, `by_employee`, `by_department`, `by_location`, `by_gate`, `gate_events`, `exceptions`, `refusals`, `audit`

### Subscription

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `state` | `unlimited`, `trial`, `active`, `grace`, `ended` | yes | unlimited is an organization without a subscription, such as a dedicated installation |
| `plan` | string or null | yes |  |
| `ends_at` | string (date-time) or null | yes |  |
| `grace_until` | string (date-time) or null | yes |  |
| `limits` | list of object | yes |  |
| `limits[].key` | `max_employees`, `max_locations`, `max_gates`, `max_operators`, `monthly_visitors`, `storage_gb` | yes |  |
| `limits[].used` | integer (int64) | yes | Storage is in bytes |
| `limits[].included` | integer (int64) or null | yes | Null without a limit |
| `limits[].firm` | boolean | yes | Whether the limit stops what goes beyond it |
| `features` | list of object | yes |  |
| `features[].key` | `advanced_reports`, `custom_branding` | yes |  |
| `features[].included` | boolean | yes |  |
| `months` | list of object | yes | Visitors who came in, this month first |
| `months[].month` | string | yes |  |
| `months[].visitors` | integer (int64) | yes |  |

### DataExport

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `status` | `pending`, `ready`, `failed`, `deleted` | yes |  |
| `requested_by` | string | yes |  |
| `file_size_bytes` | integer (int64) or null | yes |  |
| `expires_at` | string (date-time) or null | yes |  |
| `created_at` | string (date-time) | yes |  |

### ReportInfo

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `key` | [ReportKey](#reportkey) | yes |  |
| `title` | string | yes |  |
| `description` | string | yes |  |
| `dated` | boolean | yes | Whether it covers a period. The others show the present |
| `filters` | list of `location_id`, `department_id`, `employee_id`, `visitor_id`, `gate_id` | yes |  |

### Report

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `title` | string | yes |  |
| `columns` | list of object | yes |  |
| `columns[].key` | string | yes |  |
| `columns[].label` | string | yes |  |
| `columns[].kind` | `text`, `moment`, `number` | yes | A moment is a date and time as the clocks at the location show them, such as 2027-01-04T10:05 |
| `rows` | list of list of string | yes | One text for each column, empty if there is nothing to say |
| `total` | integer | yes | The rows of the whole report |
| `generated_at` | string (date-time) | yes |  |

### MeetingPerson

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `full_name` | string | yes |  |
| `designation` | string or null | yes |  |
| `department_name` | string or null | yes |  |

### ContactType

`mobile`, `email`

### DocumentType

`driving_licence`, `passport`, `voter_id`, `pan`, `aadhaar_masked`, `company_id`, `other`

### DocumentMimeType

`application/pdf`, `image/jpeg`, `image/png`

### ScanStatus

Only a clean file can be opened or reviewed. The files of failed and infected ones are deleted

`awaiting_upload`, `quarantined`, `clean`, `infected`, `failed`

### ReviewStatus

`pending`, `verified`, `rejected`

### DocumentStatus

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `scan_status` | [ScanStatus](#scanstatus) | yes |  |

### DocumentUpload

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `version` | integer (int32) | yes |  |
| `upload` | object | yes | Send exactly the announced file with this method and these headers |
| `upload.url` | string | yes |  |
| `upload.method` | `PUT` | yes |  |
| `upload.headers` | map to string | yes |  |
| `upload.expires_at` | string (date-time) | yes |  |

### VisitorFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `full_name` | string, up to 120 characters | yes |  |
| `organization` | string, up to 120 characters or null |  |  |
| `mobile` | string or null |  | Numbers without a country code are read as local ones |
| `email` | string or null |  |  |

### VisitorContact

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `value` | string | yes |  |
| `verified_at` | string (date-time) or null | yes |  |

### Visitor

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `full_name` | string | yes |  |
| `organization` | string or null | yes |  |
| `location_id` | string (uuid) or null | yes |  |
| `location_name` | string or null | yes |  |
| `mobile` | [VisitorContact](#visitorcontact) | yes |  |
| `email` | [VisitorContact](#visitorcontact) | yes |  |
| `photo_url` | string or null | yes | Works for five minutes |
| `restriction` | `blocked`, `watch`, `null` or null | yes | What the restriction list says |
| `created_at` | string (date-time) | yes |  |

### VisitorDocument

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `group_id` | string (uuid) | yes | The same for every version of a document |
| `version` | integer (int32) | yes |  |
| `document_type` | [DocumentType](#documenttype) | yes |  |
| `mime_type` | [DocumentMimeType](#documentmimetype) | yes |  |
| `file_size_bytes` | integer (int64) | yes |  |
| `scan_status` | [ScanStatus](#scanstatus) | yes |  |
| `review_status` | [ReviewStatus](#reviewstatus) | yes |  |
| `replaced` | boolean | yes | A newer version passed its safety check |
| `awaits_review` | boolean | yes | It was never reviewed, or was verified before a visit that is still to come was booked |
| `reviews` | list of [DocumentReview](#documentreview) | yes |  |
| `uploaded_at` | string (date-time) or null | yes |  |
| `retention_until` | string (date-time) or null | yes |  |
| `deleted_at` | string (date-time) or null | yes |  |
| `created_at` | string (date-time) | yes |  |

### DocumentReview

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `decision` | `verified`, `rejected` | yes |  |
| `reason` | string or null | yes |  |
| `reviewer_name` | string | yes |  |
| `created_at` | string (date-time) | yes |  |

### DocumentToReview

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `visitor_id` | string (uuid) | yes |  |
| `visitor_name` | string | yes |  |
| `version` | integer (int32) | yes |  |
| `document_type` | [DocumentType](#documenttype) | yes |  |
| `mime_type` | [DocumentMimeType](#documentmimetype) | yes |  |
| `uploaded_at` | string (date-time) | yes |  |
| `location_name` | string or null | yes |  |

### VisitCategory

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string | yes |  |
| `requires_document` | boolean | yes |  |

### BookingStatus

`pending_approval`, `approved`, `rejected`, `cancelled`, `expired`, `no_show`, `completed`

### Booking

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `status` | [BookingStatus](#bookingstatus) | yes |  |
| `source` | `online`, `invitation`, `reception`, `walk_in` | yes |  |
| `purpose` | string | yes |  |
| `category` | string or null | yes |  |
| `scheduled_start` | string (date-time) | yes |  |
| `scheduled_end` | string (date-time) | yes |  |
| `location` | object | yes |  |
| `location.id` | string (uuid) | yes |  |
| `location.name` | string | yes |  |
| `location.timezone` | string | yes |  |
| `meeting_person` | object | yes |  |
| `meeting_person.id` | string (uuid) | yes |  |
| `meeting_person.full_name` | string | yes |  |
| `meeting_person.department` | string or null | yes |  |
| `organization` | string or null | yes | Of the main visitor |
| `people` | list of [BookingPerson](#bookingperson) | yes |  |
| `request` | [BookingRequest](#bookingrequest) | yes |  |
| `needs_fallback` | boolean | yes | The meeting person cannot answer, so somebody else has to |
| `decision` | [BookingDecision](#bookingdecision) | yes |  |
| `created_at` | string (date-time) | yes |  |

### BookingDetail

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `status` | [BookingStatus](#bookingstatus) | yes |  |
| `source` | `online`, `invitation`, `reception`, `walk_in` | yes |  |
| `purpose` | string | yes |  |
| `category` | string or null | yes |  |
| `scheduled_start` | string (date-time) | yes |  |
| `scheduled_end` | string (date-time) | yes |  |
| `location` | object | yes |  |
| `location.id` | string (uuid) | yes |  |
| `location.name` | string | yes |  |
| `location.timezone` | string | yes |  |
| `meeting_person` | object | yes |  |
| `meeting_person.id` | string (uuid) | yes |  |
| `meeting_person.full_name` | string | yes |  |
| `meeting_person.department` | string or null | yes |  |
| `organization` | string or null | yes | Of the main visitor |
| `people` | list of [BookingPerson](#bookingperson) | yes |  |
| `request` | [BookingRequest](#bookingrequest) | yes |  |
| `needs_fallback` | boolean | yes | The meeting person cannot answer, so somebody else has to |
| `decision` | [BookingDecision](#bookingdecision) | yes |  |
| `created_at` | string (date-time) | yes |  |
| `history` | list of object | yes |  |
| `history[].from_status` | string or null | yes |  |
| `history[].to_status` | string | yes |  |
| `history[].changed_by` | string or null | yes | Empty for the visitor and for the system |
| `history[].reason` | string or null | yes |  |
| `history[].created_at` | string (date-time) | yes |  |

### BookingPerson

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `visitor_id` | string (uuid) | yes |  |
| `full_name` | string | yes |  |
| `is_primary` | boolean | yes | The one who booked or was invited |
| `identity_status` | `not_required`, `pending`, `verified`, `rejected` | yes | The check of the identity document for this visit |
| `checked_in_at` | string (date-time) or null | yes |  |
| `checked_out_at` | string (date-time) or null | yes |  |

### BookingRequest

The question that waits for the meeting person's answer

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `expires_at` | string (date-time) | yes |  |
| `moved` | object or null | yes | Set if the question is about another time |
| `moved.from_start` | string (date-time) | yes |  |
| `moved.from_end` | string (date-time) | yes |  |
| `moved.by` | `visitor`, `staff` | yes |  |
| `moved.reason` | string or null | yes |  |

### BookingDecision

The latest answer. After a move, it was about the earlier time

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `decision` | `approved`, `rejected` | yes |  |
| `comment` | string or null | yes |  |
| `decided_by` | string | yes |  |
| `is_override` | boolean | yes | Somebody else answered for the meeting person |
| `decided_at` | string (date-time) | yes |  |

### BookingAnswer

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `request_id` | string (uuid) | yes | The request that the person saw. If the visit has moved since, the answer is refused |
| `comment` | string, up to 300 characters or null |  | The visitor sees it |

### Reschedule

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `scheduled_start` | string (date-time) | yes |  |
| `scheduled_end` | string (date-time) | yes |  |
| `reason` | string, up to 300 characters or null |  |  |

### PublicBooking

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `status` | [BookingStatus](#bookingstatus) | yes |  |
| `tenant` | object | yes |  |
| `tenant.name` | string | yes |  |
| `tenant.slug` | string | yes |  |
| `tenant.brand_color` | string or null | yes |  |
| `location` | object | yes |  |
| `location.name` | string | yes |  |
| `location.address` | [Address](#address) | yes |  |
| `location.timezone` | string | yes |  |
| `meeting_person` | object | yes |  |
| `meeting_person.full_name` | string | yes |  |
| `meeting_person.designation` | string or null | yes |  |
| `purpose` | string | yes |  |
| `scheduled_start` | string (date-time) | yes |  |
| `scheduled_end` | string (date-time) | yes |  |
| `people` | integer (int64) | yes |  |
| `answer_by` | string (date-time) or null | yes | When the request expires |
| `comment` | string or null | yes | From whoever answered, or why the visit was cancelled |
| `changeable` | boolean | yes | Whether the visit can still be moved or cancelled |
| `passes` | list of object | yes | The passes that work, one for each person |
| `passes[].token` | string | yes | Opens the pass |
| `passes[].full_name` | string | yes |  |
| `passes[].number` | string | yes |  |
| `identity` | object | yes |  |
| `identity.state` | `not_required`, `missing`, `checking`, `waiting`, `refused`, `verified`, `rejected` | yes | refused means that the file failed its safety check |
| `identity.reason` | string or null | yes |  |
| `privacy_notice` | object or null | yes | What the visitor has to accept before sending a document |
| `privacy_notice.text` | string | yes |  |
| `privacy_notice.version` | integer (int32) | yes |  |

### PassState

used means that the person has come in, and needs the code again to leave. left means
that they have left. closed means that the visit behind the pass no longer stands.

`ready`, `too_early`, `identity_required`, `identity_rejected`, `used`, `left`, `expired`, `revoked`, `closed`

### RevokeCause

`staff`, `replaced`, `moved`, `cancelled`, `null` or null

### PublicPass

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `state` | [PassState](#passstate) | yes |  |
| `revoke_cause` | [RevokeCause](#revokecause) | yes |  |
| `tenant` | object | yes |  |
| `tenant.name` | string | yes |  |
| `tenant.brand_color` | string or null | yes |  |
| `pass` | object or null | yes |  |
| `pass.number` | string | yes | To read out to reception. It opens nothing |
| `pass.full_name` | string | yes |  |
| `pass.organization` | string or null | yes |  |
| `pass.meeting_person` | string | yes |  |
| `pass.location` | object | yes |  |
| `pass.location.name` | string | yes |  |
| `pass.location.address` | [Address](#address) | yes |  |
| `pass.location.timezone` | string | yes |  |
| `pass.scheduled_start` | string (date-time) | yes |  |
| `pass.scheduled_end` | string (date-time) | yes |  |
| `pass.valid_from` | string (date-time) | yes |  |
| `pass.valid_until` | string (date-time) | yes |  |

### StaffPass

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `number` | string | yes |  |
| `state` | [PassState](#passstate) | yes |  |
| `valid_from` | string (date-time) | yes |  |
| `valid_until` | string (date-time) | yes |  |
| `revoke_cause` | [RevokeCause](#revokecause) | yes |  |

### IssuedPass

Everything in [StaffPass](#staffpass), and

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `booking_id` | string (uuid) | yes |  |
| `full_name` | string | yes |  |
| `meeting_person` | string | yes |  |
| `location_name` | string | yes |  |
| `timezone` | string | yes |  |

### PersonPass

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `booking_visitor_id` | string (uuid) | yes |  |
| `full_name` | string | yes |  |
| `pass` | [StaffPass](#staffpass) or null | yes |  |
| `can_issue` | boolean | yes | Whether you can give this person a new pass now |
| `history` | list of object | yes |  |
| `history[].action` | `issued`, `reissued`, `revoked`, `expired`, `printed`, `link_sent` | yes |  |
| `history[].number` | string | yes |  |
| `history[].reason` | string or null | yes |  |
| `history[].by` | string or null | yes | Empty for a visitor and for the system |
| `history[].at` | string (date-time) | yes |  |

### PassPolicy

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `early_entry_minutes` | integer (int32), from 0, to 1440 | yes | How long before the start of a visit its passes begin to work |
| `grace_minutes` | integer (int32), from 0, to 1440 | yes | How long after the end of a visit somebody can still come in |
| `late_minutes` | integer (int32), from 0, to 1440 | yes | How long after the end of a visit somebody who is still inside counts as late |

### PassLayout

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `size` | `card`, `label` | yes | card is 54 by 86 mm. label is 62 by 100 mm |
| `heading` | string, up to 24 characters | yes |  |
| `color` | string or null | yes | Empty means the brand colour |
| `show_photo` | boolean | yes |  |
| `details` | list of `organization`, `meeting_person`, `department`, `location`, `category`, `valid_until` | yes |  |
| `note` | string, up to 120 characters or null | yes |  |

### PassTemplateFields

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `name` | string, up to 60 characters | yes |  |
| `is_default` | boolean | yes | Whether new passes use this design |
| `layout` | [PassLayout](#passlayout) | yes |  |

### PassTemplate

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string | yes |  |
| `is_default` | boolean | yes |  |
| `layout` | [PassLayout](#passlayout) | yes |  |
| `version` | integer (int32) | yes |  |
| `changed_at` | string (date-time) | yes |  |

### BookingPolicy

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `booking_enabled` | boolean | yes | Whether visitors can book online |
| `approval_expiry_hours` | integer (int32), from 1, to 720 | yes |  |
| `privacy_notice` | string, up to 5000 characters or null | yes |  |

### CompanyProvider

`microsoft`, `google`

### CompanySignIn

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `provider` | [CompanyProvider](#companyprovider) | yes |  |
| `directory` | string | yes |  |
| `client_id` | string | yes |  |
| `updated_at` | string (date-time) | yes |  |

### VisitorPolicy

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `contact_required` | boolean | yes | Whether reception must enter a mobile number or an email address |
| `document_retention_days` | integer (int32), from 1, to 3650 | yes |  |
| `visitor_retention_days` | integer (int32), from 1, to 3650 | yes |  |

### Error

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `error` | object | yes |  |
| `error.code` | string | yes | Stable and safe to compare |
| `error.message` | string | yes | Text for people. It may change |
| `error.request_id` | string | yes |  |
| `error.fields` | map to string |  |  |

### Session

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `access_token` | string | yes |  |
| `token_type` | `Bearer` | yes |  |
| `expires_at` | string (date-time) | yes |  |
| `next` | `none`, `mfa_verify`, `mfa_enroll` | yes |  |
| `refresh_token` | string |  |  |

### Scope

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `type` | `company`, `location`, `department`, `gate` | yes |  |
| `id` | string (uuid) | yes |  |

### Me

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `display_name` | string | yes |  |
| `employee_id` | string (uuid) or null | yes |  |
| `tenant` | object | yes |  |
| `tenant.id` | string (uuid) | yes |  |
| `tenant.name` | string | yes |  |
| `tenant.slug` | string | yes |  |
| `roles` | list of object | yes |  |
| `roles[].key` | string | yes |  |
| `roles[].name` | string | yes |  |
| `roles[].tenant_wide` | boolean | yes |  |
| `roles[].scopes` | list of [Scope](#scope) | yes |  |
| `permissions` | list of string | yes |  |
| `device` | object or null | yes |  |
| `device.id` | string (uuid) | yes |  |
| `device.status` | `pending`, `active`, `revoked` | yes |  |

### UserSession

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `client_type` | `web`, `employee_mobile`, `security_mobile` | yes |  |
| `device_id` | string (uuid) or null | yes |  |
| `ip_address` | string or null | yes |  |
| `user_agent` | string or null | yes |  |
| `created_at` | string (date-time) | yes |  |
| `last_seen_at` | string (date-time) | yes |  |
| `expires_at` | string (date-time) | yes |  |
| `current` | boolean | yes |  |

### Role

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `key` | string | yes |  |
| `name` | string | yes |  |
| `description` | string | yes |  |
| `is_system` | boolean | yes |  |
| `requires_mfa` | boolean | yes |  |
| `permissions` | list of string | yes |  |
| `user_count` | integer | yes |  |

### User

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `display_name` | string | yes |  |
| `status` | `invited`, `active`, `suspended` | yes |  |
| `employee_id` | string (uuid) or null | yes |  |
| `role_keys` | list of string | yes |  |
| `has_mfa` | boolean | yes |  |
| `last_login_at` | string (date-time) or null | yes |  |
| `created_at` | string (date-time) | yes |  |

### AuditEntry

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `actor_type` | `user`, `visitor`, `system`, `support` | yes |  |
| `actor_user_id` | string (uuid) or null | yes |  |
| `actor_name` | string or null | yes |  |
| `action` | string | yes |  |
| `resource_type` | string | yes |  |
| `resource_id` | string (uuid) or null | yes |  |
| `request_id` | string or null | yes |  |
| `ip_address` | string or null | yes |  |
| `before` | anything or null | yes | State before the change |
| `after` | anything or null | yes | State after the change |
| `created_at` | string (date-time) | yes |  |

### Notification

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `type` | `request`, `waiting`, `request_for_other`, `cancelled`, `arrived`, `left`, `late`, `emergency`, `all_clear`, `data_export_requested`, `data_export_ready`, `data_export_failed` | yes | request_for_other is a request to somebody else, which the caller can answer in the administration portal. emergency and all_clear say in body what to do. |
| `title` | string | yes |  |
| `body` | string | yes |  |
| `booking_id` | string (uuid) or null | yes |  |
| `read_at` | string (date-time) or null | yes |  |
| `created_at` | string (date-time) | yes |  |

### AlertKind

`emergency`, `all_clear`

### EmergencyAlert

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `kind` | [AlertKind](#alertkind) | yes |  |
| `message` | string | yes |  |
| `location_id` | string (uuid) | yes |  |
| `location_name` | string | yes |  |
| `timezone` | string | yes |  |
| `sent_by` | string | yes |  |
| `staff` | integer (int32) | yes |  |
| `visitors` | integer (int32) | yes |  |
| `at` | string (date-time) | yes |  |

### MessageState

`planned`, `retrying`, `sent`, `dropped`, `failed`

### Message

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `type` | string | yes | The kind of event |
| `about` | string | yes | What the event was about. It may be empty |
| `state` | [MessageState](#messagestate) | yes |  |
| `channels` | list of `email`, `sms`, `whatsapp`, `push` | yes |  |
| `attempts` | integer (int32) | yes |  |
| `problem` | `no_provider`, `refused`, `expired`, `failed`, `null` or null | yes | Why it did not arrive. The logs of the server have the details |
| `next_at` | string (date-time) or null | yes |  |
| `can_retry` | boolean | yes |  |
| `created_at` | string (date-time) | yes |  |
| `ended_at` | string (date-time) or null | yes |  |

### MessageText

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `subject` | string, up to 120 characters | yes | Empty for text messages |
| `text` | string, up to 1000 characters | yes |  |

### MessageWording

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `key` | string | yes |  |
| `audience` | `visitor`, `employee` | yes |  |
| `placeholders` | list of string | yes |  |
| `default` | [MessageText](#messagetext) | yes |  |
| `email` | [MessageText](#messagetext) or null | yes |  |
| `sms` | [MessageText](#messagetext) or null | yes |  |

### Direction

`entry`, `exit`

### GateEventType

`entry`, `exit`, `denied`, `manual_exception`

### ScanReason

`PASS_VALID`, `PASS_UNKNOWN`, `PASS_REVOKED`, `PASS_EXPIRED`, `PASS_TOO_EARLY`, `PASS_ALREADY_USED`, `BOOKING_CLOSED`, `IDENTITY_REQUIRED`, `IDENTITY_REJECTED`, `WRONG_LOCATION`, `VISITOR_RESTRICTED`, `NOT_INSIDE`, `ALREADY_CHECKED_OUT`

### Station

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string | yes |  |
| `gate_type` | `entry`, `exit`, `both` | yes |  |
| `location_id` | string (uuid) | yes |  |
| `location_name` | string | yes |  |
| `timezone` | string | yes |  |
| `allowed` | boolean | yes | The caller can scan here with the device in use |

### ScanPreview

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `decision` | `requires_operator_confirmation`, `denied` | yes |  |
| `reason_code` | [ScanReason](#scanreason) | yes |  |
| `message` | string or null | yes | What to do about a refusal |
| `location_name` | string or null | yes | Where the pass is for |
| `timezone` | string or null | yes |  |
| `visitor` | [ScannedVisitor](#scannedvisitor) | yes |  |

### ScannedVisitor

Empty for an unknown code and for a pass of another location

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `pass_number` | string | yes |  |
| `full_name` | string | yes |  |
| `organization` | string or null | yes |  |
| `category` | string or null | yes |  |
| `photo_url` | string or null | yes | Works for five minutes |
| `meeting_person` | string | yes |  |
| `department` | string or null | yes |  |
| `purpose` | string | yes |  |
| `identity_status` | `not_required`, `pending`, `verified`, `rejected` | yes |  |
| `scheduled_start` | string (date-time) | yes |  |
| `scheduled_end` | string (date-time) | yes |  |
| `valid_from` | string (date-time) | yes |  |
| `valid_until` | string (date-time) | yes |  |
| `checked_in_at` | string (date-time) or null | yes |  |
| `watch` | boolean | yes | Call the supervisor before deciding |

### Passage

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `visit_id` | string (uuid) | yes |  |
| `full_name` | string | yes |  |
| `direction` | [Direction](#direction) | yes |  |
| `at` | string (date-time) | yes |  |

### InsideVisitor

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `visit_id` | string (uuid) | yes |  |
| `booking_id` | string (uuid) | yes |  |
| `pass_number` | string | yes |  |
| `full_name` | string | yes |  |
| `organization` | string or null | yes |  |
| `photo_url` | string or null | yes | Works for five minutes |
| `meeting_person` | string | yes |  |
| `department` | string or null | yes |  |
| `purpose` | string | yes |  |
| `checked_in_at` | string (date-time) | yes |  |
| `gate_name` | string | yes |  |
| `location_id` | string (uuid) | yes |  |
| `location_name` | string | yes |  |
| `timezone` | string | yes |  |
| `scheduled_end` | string (date-time) | yes |  |
| `overdue` | boolean | yes | The time of the pass is over |

### EmergencyRegister

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `generated_at` | string (date-time) | yes |  |
| `locations` | list of object | yes |  |
| `locations[].id` | string (uuid) | yes |  |
| `locations[].name` | string | yes |  |
| `locations[].timezone` | string | yes |  |
| `locations[].people` | list of [InsideVisitor](#insidevisitor) | yes |  |

### GateEvent

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `event_type` | [GateEventType](#gateeventtype) | yes |  |
| `direction` | [Direction](#direction) | yes |  |
| `reason_code` | [ScanReason](#scanreason) | yes |  |
| `message` | string or null | yes | What a refusal meant |
| `reason` | string or null | yes | Why there was no scan |
| `at` | string (date-time) | yes |  |
| `gate_name` | string | yes |  |
| `location_name` | string | yes |  |
| `timezone` | string | yes |  |
| `operator` | string | yes |  |
| `device` | string or null | yes |  |
| `booking_id` | string (uuid) or null | yes |  |
| `pass_number` | string or null | yes |  |
| `full_name` | string or null | yes |  |

### Today

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `expected` | integer (int64) | yes | People who can still come today |
| `identity_open` | integer (int64) | yes | Expected people whose document is not accepted yet |
| `unanswered` | integer (int64) | yes | Requests that wait for the meeting person |
| `inside` | integer (int64) | yes |  |
| `overdue` | integer (int64) | yes | People inside after the time of their pass |

### Comparison

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `expected` | [Compared](#compared) | yes | People on approved visits, whether they came or not |
| `requests` | [Compared](#compared) | yes | Visits that the meeting person had to answer |
| `entries` | [Compared](#compared) | yes | People who came in |

### Compared

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `recent` | integer (int64) | yes | In the last 4 weeks |
| `before` | integer (int64) or null | yes | In the 4 weeks before. Null if none of the places is that old |

### RestrictionType

blocked keeps somebody out, watch asks the gate to call a supervisor

`blocked`, `watch`

### Restriction

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `visitor_id` | string (uuid) or null | yes |  |
| `full_name` | string or null | yes |  |
| `contact` | string or null | yes | Masked |
| `type` | [RestrictionType](#restrictiontype) | yes |  |
| `reason` | string | yes |  |
| `created_by` | string | yes |  |
| `created_at` | string (date-time) | yes |  |
| `ends_at` | string (date-time) or null | yes |  |
| `lifted_by` | string or null | yes |  |
| `lifted_at` | string (date-time) or null | yes |  |

### Device

| Field | Value | Always there | Meaning |
| --- | --- | --- | --- |
| `id` | string (uuid) | yes |  |
| `name` | string | yes |  |
| `platform` | `ios`, `android`, `web` | yes |  |
| `status` | `pending`, `active`, `revoked` | yes |  |
| `location_id` | string (uuid) | yes |  |
| `location_name` | string | yes |  |
| `gate_ids` | list of string (uuid) | yes |  |
| `registered_by` | string | yes |  |
| `created_at` | string (date-time) | yes |  |
