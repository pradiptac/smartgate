"use client";

import { useQuery } from "@tanstack/react-query";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

export type Station = Schemas["Station"];

/** The gates of the signed-in person, and what the browser in use may do there. */
export function useStations({ poll = false } = {}) {
  const { session } = useSession();
  return useQuery({
    queryKey: ["stations"],
    queryFn: () => unwrap(session.api.GET("/gate/gates")),
    refetchInterval: poll ? 5_000 : false,
  });
}

export const allows = (gate: Station, direction: Schemas["Direction"]) =>
  gate.gate_type === "both" || gate.gate_type === direction;

/** Names the location too if the gates are not all at one. */
export const gateName = (gate: Station, all: Station[]) =>
  all.some((other) => other.location_id !== gate.location_id)
    ? `${gate.name}, ${gate.location_name}`
    : gate.name;
