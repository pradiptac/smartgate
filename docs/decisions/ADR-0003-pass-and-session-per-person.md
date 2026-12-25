# ADR-0003: Passes and visit sessions belong to a person

Status: accepted, pending product owner confirmation

## Context

The blueprint allows accompanying visitors on a booking, but its schema allows one
open visit session per booking. For a group of three, two people would be inside
the building with no record, and the evacuation register would be wrong.

## Decision

`booking_visitors` lists everyone on a booking, including the primary visitor.
A pass and a visit session refer to one of those rows. Database constraints:

- at most one active pass per person per booking, so a reissue revokes the old one
  and keeps it as history;
- at most one open session per person per booking;
- at most one session per pass, which makes entry single-use even if application
  code is wrong.

A booking with one visitor behaves exactly as the blueprint describes. Approval
stays per booking. Identity review is recorded per person. A booking is completed
when everyone who entered has left.

## Consequences

Re-entry on the same pass is impossible by design (7.2). If the product owner wants
multi-entry passes, the third constraint becomes conditional on the category.
