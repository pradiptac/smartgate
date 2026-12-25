import type { Schemas } from "@gatepass/api-client";

import { fromInstant, momentAt, timeAt, todayAt } from "./time";

type Inside = Schemas["InsideVisitor"];
export type Station = Schemas["Station"];
export type Direction = Schemas["Direction"];

export const directions: Record<Direction, string> = { entry: "Coming in", exit: "Going out" };

export const allows = (gate: Station, direction: Direction) =>
  gate.gate_type === "both" || gate.gate_type === direction;

/** Names the location too if the gates are not all at one. */
export const gateName = (gate: Station, all: Station[]) =>
  all.some((other) => other.location_id !== gate.location_id)
    ? `${gate.name}, ${gate.location_name}`
    : gate.name;

const refusals: Record<Exclude<Schemas["ScanReason"], "PASS_VALID">, string> = {
  PASS_UNKNOWN: "Unknown code",
  PASS_REVOKED: "Pass withdrawn",
  PASS_EXPIRED: "Visit is over",
  PASS_TOO_EARLY: "Too early",
  PASS_ALREADY_USED: "Already used",
  BOOKING_CLOSED: "Visit called off",
  IDENTITY_REQUIRED: "Identity not checked",
  IDENTITY_REJECTED: "Document rejected",
  WRONG_LOCATION: "Wrong location",
  VISITOR_RESTRICTED: "Not allowed in",
  NOT_INSIDE: "Not inside",
  ALREADY_CHECKED_OUT: "Already left",
};

/** What a scan has shown, and what to do about it. It lets nobody through. */
export function verdict(preview: Schemas["ScanPreview"], direction: Direction) {
  const { visitor, reason_code: code } = preview;
  const zone = preview.timezone ?? "UTC";
  if (code === "PASS_VALID") {
    return direction === "entry"
      ? {
          refused: false,
          title: "Pass is valid",
          advice: "Compare the person with the photo before you let them in.",
        }
      : { refused: false, title: "May leave", advice: "Compare the person with the photo." };
  }
  const more =
    code === "PASS_TOO_EARLY" && visitor
      ? ` It starts to work ${momentAt(visitor.valid_from, zone)}.`
      : code === "WRONG_LOCATION"
        ? ` It is for ${preview.location_name}.`
        : "";
  return { refused: true, title: refusals[code], advice: `${preview.message ?? ""}${more}` };
}

/**
 * The other direction, if a scan was refused only because the gate is set to the wrong one.
 * The same code opens the way in and the way out.
 */
export function turnTo(
  { reason_code: code }: Schemas["ScanPreview"],
  direction: Direction,
  gate: Station,
): Direction | undefined {
  if (code === "PASS_ALREADY_USED" && allows(gate, "exit")) return "exit";
  if (code === "NOT_INSIDE" && direction === "exit" && allows(gate, "entry")) return "entry";
}

const events = { entry: "Came in", exit: "Went out", denied: "Refused" };

export const whatHappened = (event: Schemas["GateEvent"]) =>
  event.event_type === "manual_exception"
    ? `${events[event.direction]} without a scan`
    : events[event.event_type];

/** The time alone if it is today, and otherwise with the day. */
export const shortTime = (at: string, zone: string) =>
  fromInstant(at, zone).day === todayAt(zone) ? timeAt(at, zone) : momentAt(at, zone);

export const cameAt = (person: Inside) => shortTime(person.checked_in_at, person.timezone);

/** Those who should have left stand first. */
export const overdueFirst = (people: Inside[]) =>
  [...people].sort((a, b) => Number(b.overdue) - Number(a.overdue));
