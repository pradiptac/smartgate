// Draws the icons of the phone apps with the colours of the theme:
//   node packages/design-tokens/scripts/app-icons.mjs
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { chromium } from "@playwright/test";

import { colors } from "../src/index.ts";

const root = join(import.meta.dirname, "../../..");

/** What is on the pass: a person for employees, the frame of the scanner for guards. */
const marks = {
  employee: (colour) =>
    `<g fill="${colour}"><circle cx="512" cy="566" r="66"/><path d="M388 772a124 112 0 0 1 248 0z"/></g>`,
  security: (colour) =>
    `<path d="M400 594v-62h62M562 532h62v62M624 694v62h-62M462 756h-62v-62" fill="none" stroke="${colour}" stroke-width="44" stroke-linecap="round" stroke-linejoin="round"/>`,
};

/** A pass on its strap, in a square of 1024. */
function pass(app, { card, mark, strap, top }) {
  return `<path d="M446 ${top}h132V400H446z" fill="${strap}"/>
    <rect x="272" y="352" width="480" height="496" rx="112" fill="${card}"/>
    <rect x="412" y="404" width="200" height="52" rx="26" fill="${mark}"/>
    ${marks[app](mark)}`;
}

/** One colour only: what is dark on the pass is a hole, and a gap parts it from the strap. */
function outline(app, top) {
  return `<mask id="holes"><rect width="1024" height="1024" fill="#fff"/><rect y="328" width="1024" height="24"/>
      <rect x="412" y="404" width="200" height="52" rx="26"/>${marks[app]("#000")}</mask>
    <g mask="url(#holes)">${pass(app, { card: "#fff", mark: "none", strap: "#fff", top })}</g>`;
}

/** Scales around the middle, and moves a drawing whose strap ends below the edge to the middle. */
const sized = (scale, drawing, down = 0) =>
  `<g transform="translate(512 ${512 + down}) scale(${scale}) translate(-512 -512)">${drawing}</g>`;

const looks = {
  employee: { background: colors.lilac, card: colors.ink, mark: colors.lilac },
  security: { background: colors.ink, card: colors.card, mark: colors.ink },
};

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
const page = await browser.newPage();

async function draw(app, name, size, body, background) {
  await page.setViewportSize({ width: size, height: size });
  await page.setContent(
    `<style>body{margin:0}svg{display:block}</style><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="${size}" height="${size}">${
      background ? `<rect width="1024" height="1024" fill="${background}"/>` : ""
    }${body}</svg>`,
  );
  const image = await page.screenshot({ omitBackground: !background });
  writeFileSync(join(root, `apps/${app}-mobile/assets/${name}.png`), image);
}

for (const [app, { background, card, mark }] of Object.entries(looks)) {
  const look = { card, mark, strap: colors.strap };
  // The strap comes from above the edge, which every phone cuts in its own shape.
  await draw(app, "icon", 1024, pass(app, { ...look, top: -100 }), background);
  // Android shows only the middle two thirds for certain.
  await draw(app, "adaptive-icon", 1024, sized(0.68, pass(app, { ...look, top: -400 })));
  await draw(app, "monochrome-icon", 1024, sized(0.68, outline(app, 176), 0));
  await draw(app, "splash-icon", 512, sized(1.2, pass(app, { ...look, top: 140 }), 20));
}
await draw("employee", "notification-icon", 96, sized(1.35, outline("employee", 176), 0));
await browser.close();
