# ADR-0018: The look of the web apps

Status: accepted. Colours, typeface and navigation are now those of [ADR-0020](ADR-0020-pastel-look.md).

The product owner asked for a user interface after ReUI, shadcn and React Bits. The three web apps share one set of parts
in `packages/web-ui`, so the new look is there and not in the pages.

## What comes from where

| Source | Licence | What we use |
| --- | --- | --- |
| [shadcn/ui](https://ui.shadcn.com) | MIT | The shapes of buttons, fields, badges, cards, tables, windows, empty states, placeholders and the navigation at the side |
| [ReUI](https://reui.io) | MIT | The shapes of steps, timeline, file field and badges with a dot |
| [React Bits](https://reactbits.dev) | MIT with Commons Clause | Two ideas, written anew: numbers that run to their value, and light on the pass card. No code |
| shadcn.io | Its free plan is not for commercial use | Nothing. It is another company than shadcn/ui, which has the same basic parts |

The [notices](../../THIRD_PARTY_NOTICES.md) go with the product. Icons are from Lucide.

## Our own parts, not the packages

- The controls stay those of the browser: `select`, `dialog`, date, time and file. Phones show their own lists and
  calendars, keyboards and screen readers work, and nothing has to be loaded. The libraries bring Radix or Base UI for
  this. The strict policy for scripts and styles also stays as it is.
- A code has one field under six boxes, so a phone can fill it in.
- **Not** `motion` for two effects. The browser can do them. People who asked their device for less motion see none.

## What makes it GatePass

The colours, the typeface and the pass on its lanyard are ours. The amber of the strap marks one thing on each page: where
one is, or what waits. Red is for what must not go on.

- Colours are in `packages/design-tokens`, and the phone apps use them too. Tests check their contrast.
- `rows`, `panel` and `sheet` in `theme.css` are the frames for a list, for facts or a form, and for a table.
- `ListState` says that a list loads or is empty, `Badge` shows a state, and `Note` says something to know.
- The phone apps are not web pages and cannot use these libraries. They get the colours only.

There is no dark look. It would need a second set of colours, and nobody has asked for it.
