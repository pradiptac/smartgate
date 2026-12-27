# ADR-0020: Warm page, pastel tiles, tabs along the top

Status: accepted. Replaces the colours, the typeface and the navigation at the side of
[ADR-0018](ADR-0018-look-of-the-web-apps.md). Its other decisions stay.

The product owner sent a picture of a dashboard and said that this is the theme. We took its colours, shapes and
arrangement into our own parts. Nothing of the picture itself is in the product.

## What we took

- A cream page that turns golden towards its end, inside a peach frame on wide screens.
- Large round corners, buttons in the shape of a pill, round buttons for icons, and a black disc with an icon beside the
  heading of each part (`SectionTitle`).
- Six pastels for tiles and states, always with black text on them.
- Black for the main button. Violet for links and for what is chosen.
- Tabs along the top. The open one grows out of the page.
- Outfit as the typeface (SIL Open Font License). The one in the picture is not known to us.

## Where we differ, and why

- **A second row of pages below the tabs.** Administration has more than twenty pages. A tab stands for a group, and its
  pages are in the row. A group with one page shows that page.
- **Green and red stay for "go" and "stop"** at the gate and for what went well or wrong. A guard has to see the answer
  from a distance, and pastels do not say it.
- **Outlines of fields are darker** than in the picture, and small grey text is too. Tests check the contrast of every pair of
  colours, also on the golden end of the page.
- **The comparison on tiles is of 4 weeks with the 4 weeks before**, and not of the big number with last month. Who is inside
  at this minute says nothing about a month, and calendar months differ in their weekends. A percentage appears only from 20
  people or requests on, and nothing is compared with a time when the place was not in GatePass. It has no green or red,
  since more visitors are neither good nor bad.

Below 1024 pixels the tabs become the menu behind a button. The phone apps take over the colours. Their icons are
the pass on its strap: black with a person on lilac for employees, cream with the frame of the scanner on black for guards, so
that nobody opens the wrong one. `packages/design-tokens/scripts/app-icons.mjs` draws them. The default colour of printed passes
did not change, since customers choose it.
