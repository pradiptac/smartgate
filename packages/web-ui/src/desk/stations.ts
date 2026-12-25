"use client";

import { useQuery } from "@tanstack/react-query";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

/** The gates of the signed-in person, and what the browser in use may do there. */
export function useStations({ poll = false } = {}) {
  const { session } = useSession();
  return useQuery({
    queryKey: ["stations"],
    queryFn: () => unwrap(session.api.GET("/gate/gates")),
    refetchInterval: poll ? 5_000 : false,
  });
}
