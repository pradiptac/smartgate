import type { Schemas } from "@gatepass/api-client";
import { english, type Text, type Words } from "@gatepass/language";

import { fromInstant, momentAt, timeAt, todayAt } from "./time";

type Inside = Schemas["InsideVisitor"];
export type Station = Schemas["Station"];
export type Direction = Schemas["Direction"];

export const directions: Record<Direction, Text> = { entry: "Coming in", exit: "Going out" };

export const allows = (gate: Station, direction: Direction) =>
  gate.gate_type === "both" || gate.gate_type === direction;

/** Names the location too if the gates are not all at one. */
export const gateName = (gate: Station, all: Station[]) =>
  all.some((other) => other.location_id !== gate.location_id)
    ? `${gate.name}, ${gate.location_name}`
    : gate.name;

const refusals: Record<Exclude<Schemas["ScanReason"], "PASS_VALID">, Text> = {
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
export function verdict(
  preview: Schemas["ScanPreview"],
  direction: Direction,
  words: Words = english,
) {
  const { t, tell } = words;
  const { visitor, reason_code: code } = preview;
  const zone = preview.timezone ?? "UTC";
  if (code === "PASS_VALID") {
    return direction === "entry"
      ? {
          refused: false,
          title: t("Pass is valid"),
          advice: t("Compare the person with the photo before you let them in."),
        }
      : {
          refused: false,
          title: t("May leave"),
          advice: t("Compare the person with the photo."),
        };
  }
  const more =
    code === "PASS_TOO_EARLY" && visitor
      ? t("It starts to work {time}.", { time: momentAt(visitor.valid_from, zone, words) })
      : code === "WRONG_LOCATION"
        ? t("It is for {location}.", { location: preview.location_name ?? "" })
        : "";
  return {
    refused: true,
    title: t(refusals[code]),
    advice: [tell(preview.message ?? ""), more].filter(Boolean).join(" "),
  };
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

const events = { entry: "Came in", exit: "Went out", denied: "Refused" } as const;
const withoutScan = {
  entry: "Came in without a scan",
  exit: "Went out without a scan",
} as const;

export const whatHappened = (event: Schemas["GateEvent"], { t } = english) =>
  t(
    event.event_type === "manual_exception"
      ? withoutScan[event.direction]
      : events[event.event_type],
  );

/** The time alone if it is today, and otherwise with the day. */
export const shortTime = (at: string, zone: string, words = english) =>
  (fromInstant(at, zone).day === todayAt(zone) ? timeAt : momentAt)(at, zone, words);

export const cameAt = (person: Inside, words = english) =>
  shortTime(person.checked_in_at, person.timezone, words);

/** Those who should have left stand first. */
export const overdueFirst = (people: Inside[]) =>
  [...people].sort((a, b) => Number(b.overdue) - Number(a.overdue));
