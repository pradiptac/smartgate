# ADR-0008: Booking and approval

Status: accepted

## Who decides

The person to meet answers a request. Nobody else can, however much they may do otherwise,
with one exception: a holder of `booking.approve.override`, which only administrators have
by default. They must say why, the visitor reads it, and the record says it was an override.

If the person to meet has no account, is inactive or lost the permission, the request goes to
those administrators at once, and again when that happens while a request is open. Without
this, a visitor would wait for an answer that cannot come.

## One request, one answer

A booking keeps its history, and every question to the host is a row of its own in
`booking_approvals`. An answer names the request it answers. If the visit has moved since the
host opened it, the answer is refused, because it was about another time.

The API locks the booking, checks it, writes the answer, the history, the audit entry and the
messages in one transaction. The database refuses a status without its decision, so a mistake
in the code cannot approve a visit either.

## Moving a visit

| Who moves it | What follows |
| --- | --- |
| The visitor or reception | The host is asked again, also if the visit was approved |
| The host | Approved at the new time. The visitor is told and can move or cancel |

Moving a declined, cancelled or expired visit is not possible. The visitor books again.

## The visitor's link

Visitors have no account. The link to a booking is what lets them follow, move and cancel it.
Its token is 256 bits, computed from the booking with `GATEPASS_LOOKUP_KEY`, and only its hash
is stored. So every message can carry the link although the database holds nothing that opens
a booking. The token stands behind the `#` of the address, which browsers do not send to web
servers, and the page shows no names of visitors and no contact details.

The price: whoever holds the link can cancel the visit, and one link cannot be replaced by
another.

## Time

Reminders, expiry and the end of a visit are outbox events with a date. Each one looks at the
booking again when it is due and does nothing if that has changed. A request expires after the
period the organization sets, or when the visit would begin. A visit where nobody came is
closed an hour after its end.

## Identity is a separate matter

Approval says that somebody wants to meet the visitor. Whether the visitor is who they claim
is reviewed by reception, for each visit, and stored with the person on the booking. Neither
waits for the other.

## Repeated requests

Creating a booking needs an `Idempotency-Key`. The same key with the same content returns the
first booking; with other content it is refused. Keys are kept for a day.
