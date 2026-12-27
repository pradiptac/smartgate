import { expect, test } from "vitest";

import { change } from "./compare";

test.each([
  [130, 100, "+30%"],
  [75, 100, "\u221225%"],
  [100, 100, "±0%"],
  [1004, 1000, "±0%"],
  [0, 40, "\u2212100%"],
  [90, 20, "+350%"],
  // Too few to compare, and a place that was not there yet.
  [30, 19, undefined],
  [5, 0, undefined],
  [500, null, undefined],
])("%i after %s is %s", (recent, before, text) => {
  expect(change(recent, before)).toBe(text);
});
