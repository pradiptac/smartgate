import { useQuery } from "@tanstack/react-query";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

/** Everybody inside, by location. */
export function useRegister() {
  const { session } = useSession();
  return useQuery({
    queryKey: ["register"],
    queryFn: () => unwrap(session.api.GET("/gate/emergency-register")),
    refetchInterval: 15_000,
    // Without a connection it has to fail and say so, and not wait silently.
    networkMode: "always",
  });
}

/** What was sent in an emergency, the latest first. */
export function useAlerts() {
  const { session } = useSession();
  return useQuery({
    queryKey: ["alerts"],
    queryFn: () => unwrap(session.api.GET("/gate/emergency-alerts")),
    refetchInterval: 15_000,
  });
}
