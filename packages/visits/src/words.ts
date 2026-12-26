import { ApiError, type Schemas } from "@gatepass/api-client";
import type { Text } from "@gatepass/language";

import { momentAt, toInstant } from "./time";

type Booking = Schemas["Booking"];
type Step = Schemas["BookingDetail"]["history"][number];

export const visitStates: Record<Schemas["BookingStatus"], string> = {
  pending_approval: "Waiting for an answer",
  approved: "Approved",
  rejected: "Declined",
  cancelled: "Cancelled",
  expired: "Expired without an answer",
  no_show: "Nobody came",
  completed: "Completed",
};

export const identityStates: Record<Schemas["BookingPerson"]["identity_status"], string> = {
  not_required: "No document needed",
  pending: "Identity not checked yet",
  verified: "Identity verified",
  rejected: "Document rejected",
};

/** "Meera Nair and 2 more". */
export function visitorNames({ people }: Pick<Booking, "people">) {
  const main = people[0]?.full_name ?? "";
  return people.length > 1 ? `${main} and ${people.length - 1} more` : main;
}

export const answerBy = (visit: Pick<Booking, "request" | "location">) =>
  visit.request && momentAt(visit.request.expires_at, visit.location.timezone);

/** What one step in the history of a visit was. */
export function stepName({ from_status: from, to_status: to }: Step) {
  if (!from) return "Requested";
  if (from === "approved" && to === "approved") return "Moved to another time";
  if (to === "pending_approval") return "Another time requested";
  return visitStates[to as Booking["status"]];
}

/** Turns a day and two times, as clocks show them at a location, into a request. */
export function readTimes(values: { day?: string; from?: string; until?: string }, zone: string) {
  const { day = "", from = "", until = "" } = values;
  const scheduled_start = toInstant(day, from, zone);
  const scheduled_end = toInstant(day, until, zone);
  if (scheduled_start && scheduled_end) return { scheduled_start, scheduled_end };
  const missing: Record<string, Text> = {};
  if (!scheduled_start) missing.scheduled_start = "Choose a day and when the visit starts.";
  if (!scheduled_end) missing.scheduled_end = "Choose when the visit ends.";
  throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", missing);
}
