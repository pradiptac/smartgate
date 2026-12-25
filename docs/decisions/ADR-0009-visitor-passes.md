# ADR-0009: Visitor passes

Status: accepted. Who a pass belongs to and why it works once is in
[ADR-0003](ADR-0003-pass-and-session-per-person.md).

## The token

The blueprint asks for a random token of which only the hash is stored. Then nobody could show
the code again: not the page of the visit, not a later message, not the card that reception
prints. So the token is computed, like the link to a booking:

- the pass gets a random ID, which appears in no message and on no public page
- the token is an HMAC-SHA-256 of that ID with a key that the database does not have
  (`GATEPASS_LOOKUP_KEY`), 256 bits long
- the database stores the hash of the token

To somebody without the key the token looks random, and a copy of the database opens nothing.
**The price: somebody with both a copy of the database and the key can compute the codes.** The
key belongs in a secret manager, apart from the database.

In front of the token stands the ID of the tenant, so that the API knows where to look. It is
random too and names nobody, but it shows that two passes belong to the same organization.

## What the code says

`https://<visitor app>/p#<token>`. Any phone camera opens the pass with it. The part behind `#`
is not sent to web servers. It contains no name, date, place or number. A gate scanner uses only
the text after `#`.

The number on the pass, such as `BP9J-X6ZD`, is for reading out to reception. It opens nothing.

## When a pass exists

| Event | Passes |
| --- | --- |
| The visit is approved, or an employee invites somebody | One for each person |
| The visitor or reception moves the visit | Withdrawn. New ones follow the next approval |
| The host moves the visit | Withdrawn, and new ones issued at once |
| The visit is cancelled | Withdrawn |
| Reception replaces a pass | The old code stops working in the same transaction |
| Reception withdraws a pass | It stops working. The visit stays approved |
| Somebody comes in | Used. It works again only for leaving |
| They leave | Over. It works no more ([ADR-0010](ADR-0010-gates.md)) |
| The visitor is put on the restriction list | Withdrawn |
| The visit is over and the pass was not used | Expired |

The database refuses to move or cancel a booking that still has a working pass, and to issue a
pass without an approval or after an entry. A mistake in the code therefore cannot leave a
working code behind.

A pass is valid from 30 minutes before the visit until 30 minutes after it. Organizations can
change both. Its state is worked out from the time whenever it is read, so an expired pass is
refused even if the worker is down.

## Identity comes beside the pass, not before it

A pass is issued before reception has checked the identity document, because the visitor needs
it to find the place and to be recognized. It says that reception comes first, does not open a
gate, and no visitor card can be printed until the check is done.

## Locations

A location with requests or approved visits cannot be deactivated. The administrator cancels or
moves them first, so every visitor is told. The alternative, withdrawing passes silently, would
leave people in front of a closed door.

## What a pass shows

Whoever has the code sees the name, organization, host, place and time while the pass is good,
and only the name of the organization that issued it afterwards. Never contacts, a photograph,
or anything about an identity document except whether reception has to see it. The photograph is
printed only on the card that reception hands out.

## Drawing passes

The API draws PDF files itself, in `internal/paper`. Text becomes outlines, because the PDF
libraries for Go that we tried garble Indian scripts. A tenant chooses the size, heading,
colour, lines and a note. It cannot hide the name or shrink the code, and a pass keeps the
version of the design it was issued with.
