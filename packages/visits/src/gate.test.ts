import { expect, test } from "vitest";

import type { Schemas } from "@gatepass/api-client";

import { gateName, overdueFirst, turnTo, verdict, whatHappened, type Station } from "./index";

const preview = (reason_code: Schemas["ScanReason"], more = {}) =>
  ({
    reason_code,
    message: "A message.",
    location_name: "Plant 2",
    timezone: "Asia/Kolkata",
    visitor: { valid_from: "2027-01-04T04:00:00Z" },
    ...more,
  }) as Schemas["ScanPreview"];
const gate = (more = {}) =>
  ({
    name: "Main gate",
    location_id: "a",
    location_name: "Office",
    gate_type: "both",
    ...more,
  }) as Station;

test("only a valid pass is not refused, and its words follow the direction", () => {
  expect(verdict(preview("PASS_VALID"), "entry")).toMatchObject({
    refused: false,
    title: "Pass is valid",
  });
  expect(verdict(preview("PASS_VALID"), "exit")).toMatchObject({
    refused: false,
    title: "May leave",
  });
  expect(verdict(preview("VISITOR_RESTRICTED"), "entry")).toEqual({
    refused: true,
    title: "Not allowed in",
    advice: "A message.",
  });
});

test("a refusal says when or where the pass works", () => {
  expect(verdict(preview("PASS_TOO_EARLY"), "entry").advice).toMatch(/starts to work .*09:30/);
  expect(verdict(preview("WRONG_LOCATION"), "entry").advice).toBe("A message. It is for Plant 2.");
  expect(verdict(preview("PASS_UNKNOWN", { visitor: null, message: null }), "entry").advice).toBe(
    "",
  );
});

test("offers the other direction only where that is the reason and the gate allows it", () => {
  expect(turnTo(preview("PASS_ALREADY_USED"), "entry", gate())).toBe("exit");
  expect(
    turnTo(preview("PASS_ALREADY_USED"), "entry", gate({ gate_type: "entry" })),
  ).toBeUndefined();
  expect(turnTo(preview("NOT_INSIDE"), "exit", gate())).toBe("entry");
  expect(turnTo(preview("NOT_INSIDE"), "exit", gate({ gate_type: "exit" }))).toBeUndefined();
  expect(turnTo(preview("VISITOR_RESTRICTED"), "entry", gate())).toBeUndefined();
});

test("names a gate with its location where that tells gates apart", () => {
  const other = gate({ location_id: "b" });
  expect(gateName(gate(), [gate()])).toBe("Main gate");
  expect(gateName(gate(), [gate(), other])).toBe("Main gate, Office");
});

test("says what happened, and lists the overdue first", () => {
  const event = { event_type: "manual_exception", direction: "exit" } as Schemas["GateEvent"];
  expect(whatHappened(event)).toBe("Went out without a scan");
  const people = [{ overdue: false }, { overdue: true }] as Schemas["InsideVisitor"][];
  expect(overdueFirst(people)).toEqual([{ overdue: true }, { overdue: false }]);
});
