# ADR-0013: Notifications

Status: accepted. Secrets in messages are in [ADR-0005](ADR-0005-secrets-in-the-outbox.md), push in
[ADR-0012](ADR-0012-mobile-apps.md).

## A message never undoes what it tells about

A change and the event that tells about it are written in one transaction. The worker sends later. If
a provider fails, the visit is still approved and the visitor still inside. The worker tries eight
times with growing gaps, then the message is marked as failed. It stays in the log, and an
administrator can have it sent again if it still makes sense: a late reminder does not, and neither
does a verification code.

## Sent at least once

A worker that stops after handing a message over, but before writing that down, would send it again.
The provider's answer is therefore recorded in a transaction of its own right after sending, and a
repeat checks it first. A crash in the moment between the two can still cause a second copy. That is
the better mistake: nobody misses a message.

- Emails carry an ID made from the event, so mail programs that check it show one.
- Entries in the inbox have an ID made from the event and the person, so there is only one.

## Channels

Email, text message, WhatsApp and phone push are one Go interface each. A contact gets one of the
first three. Without a provider the message fails with that reason, and does so visibly in the log.
WhatsApp has the interface but no provider: a company account, the consent of the recipient and
approved texts have to come first.

## Organizations change the first sentence

The key text of a message can be changed for each message and channel. The time, the place, remarks and links
are added by GatePass, so that no change can lose them. Unknown placeholders are refused when saving.
Texts with codes and password links cannot be changed. That keeps them recognizable, and an
administrator cannot turn them into something else.

## The log does not say who or what

It shows the kind of message, the channel, the outcome and the attempts. Contacts and texts are
encrypted in the outbox, and removed once a message has ended.

## Late visitors

Each entry plans a look at the end of the visit plus the time that the organization sets. If the
person is still inside, the host and everybody who can record exits there are told, once. If the
visit was extended, the look moves with it.

## Emergency alerts

An alert is sent by a person with its own permission, for one location. It goes to everybody
who works there, has a visitor there, or is inside as a visitor. Each person and channel is one event,
so one bad address delays nobody. The worker has four extra loops that only send alerts, so they do not wait
behind other messages. After an hour an alert that was not sent is dropped: it would mislead.

Unlike other push messages, an alert shows its text on locked screens, because seconds count. The form says
so, and asks not to name visitors.

An alert is a help and not a safety system. It depends on networks, providers and phones. Sirens, drills
and the printed register stay necessary.
