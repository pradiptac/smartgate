import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useNetworkState } from "expo-network";
import * as SecureStore from "expo-secure-store";

import { ApiError, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import type { Text } from "@gatepass/language";

/**
 * The gates of the signed-in person, and what this phone may do there. It asks all the time,
 * so that an approval, a revoked phone and a lost connection show at once.
 */
export function useStations() {
  const { session } = useSession();
  return useQuery({
    queryKey: ["stations"],
    queryFn: () => unwrap(session.api.GET("/gate/gates")),
    refetchInterval: 5_000,
    networkMode: "always",
  });
}

const GATE = "gatepass.gate";

/** The gate where this phone works, and all others where it could. */
export function useGate() {
  const queries = useQueryClient();
  const stations = useStations();
  const wanted = useQuery({
    queryKey: ["chosen-gate"],
    queryFn: () => SecureStore.getItemAsync(GATE).catch(() => null),
    staleTime: Infinity,
  });
  const open = stations.data?.items.filter((gate) => gate.allowed) ?? [];
  const choose = (id: string) => {
    queries.setQueryData(["chosen-gate"], id);
    void SecureStore.setItemAsync(GATE, id).catch(() => undefined);
  };
  return {
    stations,
    open,
    gate: open.find(({ id }) => id === wanted.data) ?? open[0],
    ready: !stations.isPending && !wanted.isPending,
    choose,
  };
}

export function useInside() {
  const { session } = useSession();
  return useQuery({
    queryKey: ["inside"],
    queryFn: () => unwrap(session.api.GET("/gate/current-inside")),
    refetchInterval: 20_000,
  });
}

/** Everything on screen that changes when somebody comes or goes. */
export function useInsideChanged() {
  const queries = useQueryClient();
  return () =>
    Promise.all(
      ["inside", "register", "gate-events"].map((name) =>
        queries.invalidateQueries({ queryKey: [name] }),
      ),
    );
}

/** Why nobody can be checked now, if that is so. Every decision needs the server. */
export function useOutage(): Text | undefined {
  const { isConnected } = useNetworkState();
  const { error } = useStations();
  if (isConnected === false) return "This phone has no connection.";
  if (error instanceof ApiError && error.status === 0) return "GatePass can’t be reached.";
}
