# ADR-0005: Secrets in the outbox

Status: accepted

## Context

OTPs and pass links must be delivered by the worker from the transactional outbox,
but raw OTPs and tokens must never be stored.

## Decision

A secret needed for delivery goes into `outbox_events.secret_ciphertext`, encrypted
with AES-256-GCM and bound to the tenant and the event ID, never into `payload`. The worker erases it in
the same transaction that marks the event delivered or dead. A constraint rejects
a finished event that still holds one.

Tables that authenticate a secret keep only a hash. An OTP has a million possible
values, so it is stored as an HMAC with a server key: a database dump alone cannot
be brute-forced.

## Alternatives

Generating the token in the worker would avoid storing it, but a retry after an
uncertain send would invalidate the link the visitor already received.
