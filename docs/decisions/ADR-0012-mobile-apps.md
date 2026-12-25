# ADR-0012: Mobile apps

Status: accepted. The rules at the gate are in [ADR-0010](ADR-0010-gates.md).

## Push messages name nobody

A push passes through Expo, Google and Apple and shows on locked screens. It says that a visitor
has arrived, or that somebody would like to visit, and carries the ID of the booking. The app loads
the names after it has checked who is signed in. An opened message waits for the sign-in and then
leads to the visit.

The token of a phone belongs to a session. Signing out, a revoked session or another person
on the same phone ends the messages. The inbox in the app is the record; a push only points to it, so a
lost push loses nothing.

Expo delivers to Google and Apple with one interface and one token format. Without
`GATEPASS_PUSH_PROVIDER` nothing is sent. Another provider is one Go type.

## The security app decides nothing

It asks the server what a code is good for, shows the answer and the photograph, and sends the
decision of the guard. There is no path from the camera to an entry.

- **The code** stays in memory for as long as the question is open: until the decision, for two
  minutes, or until the app goes to the background. It is never in storage, in the address
  of a screen or in a log.
- **One look counts once.** The camera reports a code many times a second. The app asks about it
  again only after it was out of view, or when the direction changes.
- **One decision counts once.** Every question gets one idempotency key, and all repeats of its
  confirmation carry it. A guard whose connection breaks can press again.
- **The phone** has a credential in the Keychain or Keystore. It stays after signing out, so that a
  phone is approved once and not for each shift. The app asks every five seconds whether it is still
  approved.
- **The lock.** After a minute in the background, ten minutes without use, or a restart, the app
  asks for the face, finger or code that opens the phone. A phone without a screen lock asks for
  the password. The server ends a session after 12 hours, and after 4 hours without a request. An open
  scanner keeps asking, so the server alone would not notice an idle phone; a locked app asks nothing.

## Tests run the apps in a browser

The apps are built for the browser too, only for the end-to-end tests. That runs the real code
against the real API, with a camera that sees a pass. It does not show how the camera, the lock,
push messages or the native tab bar behave on a phone. Those need a device.

## Alternatives

Checking codes on the phone would work without a connection. It would need the list of
valid passes on every phone, and two gates could let in the same pass.
