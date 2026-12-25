import { describe, expect, it } from "vitest";

import { details, sentence } from "./audit-words";

describe("audit log in words", () => {
  it("says what happened, also for actions it does not know", () => {
    expect(sentence("auth.login")).toBe("signed in");
    expect(sentence("role.updated")).toBe("updated a role");
    expect(sentence("employee.created")).toBe("created an employee");
    expect(sentence("visitor.document.verified")).toBe("verified a visitor document");
  });

  it("shows only what changed", () => {
    expect(
      details({ name: "Side", status: "active" }, { name: "Goods", status: "active" }),
    ).toEqual([{ name: "name", before: "Side", after: "Goods" }]);
    expect(details(null, { gate_ids: ["a", "b"], on: true, note: null })).toEqual([
      { name: "gate ids", before: undefined, after: "a, b" },
      { name: "on", before: undefined, after: "yes" },
      { name: "note", before: undefined, after: "nothing" },
    ]);
    expect(details(null, null)).toEqual([]);
  });
});
