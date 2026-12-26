import { expect, test } from "vitest";

import type { Schemas } from "@gatepass/api-client";

import { filled, nameOf, outcome } from "./message-words";

const message: Schemas["Message"] = {
  id: "1",
  type: "booking.tell_visitor",
  about: "approved",
  state: "sent",
  channels: ["email"],
  attempts: 1,
  problem: null,
  next_at: null,
  can_retry: false,
  created_at: "",
  ended_at: null,
};

test("names messages, also one that is new", () => {
  expect(nameOf(message)).toBe("Visit approved, to the visitor");
  expect(nameOf({ type: "booking.tell_host", about: "arrived" })).toBe(
    "Visitor has arrived, to an employee",
  );
  expect(nameOf({ type: "emergency.tell", about: "all_clear" })).toBe("All clear");
  expect(nameOf({ type: "parking.full_soon", about: "" })).toBe("parking full soon");
});

test("says how it went", () => {
  expect(outcome(message)).toBe("By email");
  expect(outcome({ ...message, channels: [], problem: "no_provider" })).toBe(
    "GatePass has no provider for this kind of message",
  );
  expect(outcome({ ...message, attempts: 8, problem: "refused" })).toBe(
    "By email. The address was refused. 8 attempts",
  );
});

test("fills in an example and leaves what it does not know", () => {
  expect(filled("{host} expects {visitor}. {else}")).toBe("Asha Menon expects Meera Nair. {else}");
});
