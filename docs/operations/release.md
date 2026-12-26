# Release checklist

Copy it for each release. A step that was skipped is written down with the reason.

## Before

- [ ] CI is green on the commit: tests, speed, security, end to end, installation with restore
- [ ] Migrations add before they remove: the version before this one still works with the new database
- [ ] `openapi.yaml` stays compatible with app versions that are in use. If not: a new minimum version is planned
- [ ] New settings are in `.env.example` and `settings.env.example`, and have a safe default
- [ ] Changes to roles, retention or messages are in the notes for customers
- [ ] The version has a tag, and the notes say what changed and what to do
- [ ] The [UAT checklist](../testing/uat-checklist.md) is signed for a first release or a large one

## Web, API and worker

- [ ] Staging: update, sign in, book, approve, scan in and out
- [ ] A backup from today exists and was checked
- [ ] Production: `/migrate up`, then API and worker, then web apps, outside the busy hours at gates
- [ ] Watch the dashboard for 30 minutes: failures, speed at gates, waiting work

**Going back:** install the version before. Do not run `/migrate down` on real data: some steps delete columns.

## Mobile apps

- [ ] `version` in `app.json` is higher
- [ ] Tested on a real iPhone and a real Android phone: camera, flashlight, lock, push message, bad network
- [ ] The source maps of the build are kept, to read failure reports
- [ ] Released in steps (Play Store 10%, App Store phased), watching `gatepass_app_failures_total`
- [ ] Only for a hole in security, or a contract that old apps cannot speak: set `GATEPASS_MINIMUM_APPS`. First check that the
  new version can be downloaded everywhere. **Tell guards beforehand: an outdated app cannot scan until it is updated**

## First release of all

- [ ] External penetration test, findings closed ([security review](../testing/security-review.md))
- [ ] Legal review of the privacy notice, retention periods and handling of identity documents
- [ ] Hosting, domains, certificates, separate staging with invented data only
- [ ] SMS sender registered (DLT) or SMS left out knowingly
- [ ] Restore practised on another server, times written down
- [ ] Names in the [incident plan](incident-response.md), alerts arrive, a check from outside runs
- [ ] App Store and Play Store accounts, privacy details, app IDs final
- [ ] Limits and prices of the plans decided
