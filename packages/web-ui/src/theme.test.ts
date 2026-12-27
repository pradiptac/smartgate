// @vitest-environment node
import { readFileSync } from "node:fs";
import { expect, test } from "vitest";

import { colors } from "@gatepass/design-tokens";

const css = readFileSync(new URL("./theme.css", import.meta.url), "utf8");

test("the web theme and the mobile apps use the same colours", () => {
  const inCss = Object.fromEntries(
    [...css.matchAll(/--color-([a-z-]+): (#[0-9a-f]{6});/g)].map(([, name, value]) => [
      name!.replace(/-(.)/g, (_, letter: string) => letter.toUpperCase()),
      value,
    ]),
  );
  expect(inCss).toEqual(colors);
});

function contrast(a: string, b: string) {
  const [light, dark] = [a, b]
    .map((hex) => {
      const [r, g, blue] = [1, 3, 5].map((i) => {
        const c = parseInt(hex.slice(i, i + 2), 16) / 255;
        return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * r! + 0.7152 * g! + 0.0722 * blue!;
    })
    .sort((x, y) => y - x);
  return (light! + 0.05) / (dark! + 0.05);
}

const pairs: [string, string][] = [
  [colors.ink, colors.page],
  [colors.muted, colors.page],
  [colors.muted, colors.card],
  [colors.card, colors.green],
  [colors.card, colors.ink],
  [colors.card, colors.inkSoft],
  [colors.accent, colors.page],
  [colors.accent, colors.accentSoft],
  [colors.muted, colors.accentSoft],
  ...[colors.ink, colors.muted, colors.accent, colors.danger].map(
    (text) => [text, colors.glow] as [string, string],
  ),
  ...[colors.sand, colors.sky, colors.lilac, colors.peach, colors.orchid, colors.rose].map(
    (pastel) => [colors.ink, pastel] as [string, string],
  ),
  [colors.green, colors.page],
  [colors.danger, colors.card],
  [colors.ink, colors.dangerSoft],
  [colors.danger, colors.dangerSoft],
  [colors.ink, colors.strapSoft],
  [colors.green, colors.greenSoft],
  [colors.card, colors.danger],
];
test.each(pairs)("%s on %s is readable", (text, background) => {
  expect(contrast(text, background)).toBeGreaterThanOrEqual(4.5);
});

test("the outline of a field stands out from the field and from the page", () => {
  expect(contrast(colors.edge, colors.card)).toBeGreaterThanOrEqual(3);
  expect(contrast(colors.edge, colors.glow)).toBeGreaterThanOrEqual(3);
  expect(contrast(colors.edge, colors.page)).toBeGreaterThanOrEqual(3);
});
