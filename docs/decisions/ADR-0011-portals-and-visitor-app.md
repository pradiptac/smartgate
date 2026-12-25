# ADR-0011: Portals and the visitor app

Status: accepted

## Reception and administration share their screens

Visits, visitors, documents, passes, the restriction list and the people inside are needed at
the desk and in the administration. The screens live once, in `packages/web-ui/src/desk`, and
each app chooses which it shows. Scanning stays in the reception app alone, because a device is
approved for a gate, and the browser of an administrator is not at one.

The menu follows the permissions of the person. That is a convenience: every page asks the
API, and says so if the API refuses. The end-to-end test opens such a page by its address.

## The visitor app keeps nothing

It can be put on the home screen, and works the same without that. Its service worker holds two
files, a page that says there is no connection and the style sheet of that page. Everything else
goes to the network. A list of what must not be cached would forget the next thing we add, so the
worker names what it may keep instead.

A visitor without a connection therefore does not see their pass in the app. They can save it as
a PDF file, which is their choice and not ours.

## Alternatives

One web app for staff, with a menu that differs by role, would share even more. Reception and
gates then would load the whole administration, and a mistake in one would take down the other.
