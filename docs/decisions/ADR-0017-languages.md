# ADR-0017: Hindi for visitors and guards

Status: accepted.

Visitors and guards use GatePass without a training, often in Hindi. Hosts, reception and administrators
work in English, so only the visitor pages and the security app speak both.

## The English text is the key

`packages/language/src/hi.ts` holds the Hindi for each English text. The code keeps its readable sentences
(`t("Show more")`), and there is no second list of names for them.

- A text without Hindi does not compile. A test finds texts that nobody uses any more, and names in braces that
  got lost.
- Messages of the server stay in English in the API, since codes and not texts are its contract. The app looks each one
  up. A test reads the Go source, so a new or changed message without Hindi fails.
- Whoever changes an English text has to look at the Hindi, as its key changes too.
- **Not** a library such as i18next: two languages, no plural rules beyond one and many, and dates come from `Intl`.

A third language is a file like `hi.ts` and a line in `languages`.

## Which language

What the person chose, or else the first language of the browser or phone that GatePass speaks, or else English.

- The visitor pages keep the choice in the cookie `language`. It names a language and nothing else, and is needed for what the
  visitor asked for. The page is rendered in that language, so nothing changes under the reader's eyes, and
  English readers do not load the Hindi. Changing keeps what was typed.
- The app keeps it on the phone, not with the account: guards share a phone, and the choice has to work before anybody signs in.
- The button for a language carries its own name in its own script.

## What stays as written

Names, reasons and notices are shown as people wrote them. Text messages, emails and the printed pass are in English:
GatePass does not know the language of somebody who was invited, and in India each text message has to be registered
word for word before it may be sent.

An alert is read by many people on many phones. A guard who works in Hindi gets a draft with the Hindi text and
the English one below it.
