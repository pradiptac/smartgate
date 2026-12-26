import { expect, test } from "vitest";

import { size, standing, usage } from "./plan-words";

test("a limit says what happens at it and beyond it", () => {
  const gates = { key: "max_gates", included: 2, firm: true } as const;
  expect(usage({ ...gates, used: 1 }).note).toBeUndefined();
  expect(usage({ ...gates, used: 2 }).note).toMatch(/^All used/);
  expect(usage({ ...gates, used: 3 }).note).toMatch(/keep working/);
  const visitors = { key: "monthly_visitors", included: 10, firm: false } as const;
  expect(usage({ ...visitors, used: 10 }).note).toBeUndefined();
  expect(usage({ ...visitors, used: 11 }).note).toMatch(/visitors still come in/);
  expect(usage({ ...visitors, used: 11, included: null })).toMatchObject({
    included: "No limit",
    share: undefined,
    note: undefined,
  });
});

test("sizes read well", () => {
  expect([0, 1, 1_400_000, 5e9].map(size)).toEqual(["0 KB", "1 KB", "1.4 MB", "5 GB"]);
});

test("the end of a subscription says what still works", () => {
  const paid = {
    plan: "Business",
    ends_at: "2027-01-10T12:00:00Z",
    grace_until: "2027-01-24T12:00:00Z",
    limits: [],
    features: [],
    months: [],
  };
  expect(standing({ ...paid, state: "active" }).title).toBe("Business");
  expect(standing({ ...paid, state: "trial" }).title).toBe("Business, trial");
  expect(standing({ ...paid, state: "grace" }).title).toContain("24");
  expect(standing({ ...paid, state: "ended" }).text).toContain("Nothing is deleted");
});
