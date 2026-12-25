# ADR-0010: Gates

Status: accepted. Which events are recorded is in [ADR-0004](ADR-0004-gate-events-and-audit.md).

## Looking and deciding are two requests

| Request | Does |
| --- | --- |
| `/gate/scan/validate` | Shows what the pass is good for, with the photograph, host and times. Opens nothing |
| `/gate/entry/authorize`, `/gate/exit/authorize` | Checks everything again and records the passage |

A valid code says nothing about who holds it. Only the person at the gate can compare a face
with a photograph, so GatePass never lets anybody in on a scan alone. The answer to the first
request is not a promise: the pass can be withdrawn while the operator looks.

The second request needs an `Idempotency-Key`. If the answer gets lost and the client asks
again, it gets the first answer and no second entry. The same key for another passage is
refused.

## One entry, one exit

The API locks the booking, reads the pass again, spends it with one conditional update, opens
the visit and writes the gate event and the audit entry in one transaction. Behind it stand the
unique indexes of [ADR-0003](ADR-0003-pass-and-session-per-person.md) and triggers in the
database: no entry without a spent pass, an approved visit at this location, a checked identity
and a gate that lets people in; an entry never changes; a visit ends once.

Leaving is easier than coming in, on purpose. An expired pass and somebody on the restriction
list can always leave.

## Who may scan

Three things have to be right at once: the permission, a role that covers the gate, and a
device that a supervisor approved for this gate. They are looked up for every request, so a
revoked device stops at once.

A browser is a device too. Its credential is in a cookie that scripts cannot read, and it stays
after signing out, so that a desk is approved once and not once for each guard.

## Exceptions replace the scan, never a check

The blueprint lets a supervisor authorize an exception, but not what it may skip. Here it stands
in for the scan only. Somebody whose phone is empty can be let in by the number of the pass; a
withdrawn, expired or used pass, a missing identity check or a restriction is refused as always.
If the pass itself is the problem, reception solves it there: it issues another pass or checks the
document, and that is on record.

- An entry needs `gate.exception.authorize`, which the blueprint does not list, and an approved
  device.
- An exit needs `visitor.manual_checkout` and no device: often nobody is at the gate any more
  when somebody notices.
- Both need a reason, which is kept with the name of whoever gave it.

## Started visits

Once somebody has come in, a booking can be neither moved nor cancelled. It is completed when
everybody who came has left and nobody else can still come. A visitor who is inside after the
end of the visit stays on every list, marked as late, until somebody records the exit.

## Restriction list

An entry names a visitor, or a mobile number or email address, which also works for somebody
who has never been here. `blocked` stops bookings, approvals, passes and entries, and withdraws
the passes that exist. `watch` lets the person in, and tells the operator to call a supervisor.

- The visitor is told only that the booking is not possible.
- Staff see that there is a restriction. The reason is only for holders of `visitor.restrict`.
- Lifting an entry does not bring passes back.

**What it cannot do:** people who come along are often known by name only. A name is not enough to
find somebody on the list, because strangers share names.

## Emergency register

It lists visitors who are inside, by location. It loads again every 15 seconds, always says when
it was made, and says in red when the server cannot be reached. It prints with a box to tick for
each person. It does not list employees.

## At the desk

The field for the code reader keeps the focus. Readers behave like keyboards and end with Enter:
if the focus were on "Let in", the next scan would confirm an entry that nobody has looked at.
