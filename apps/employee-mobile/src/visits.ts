import { useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { dayAt } from "@gatepass/visits";

export type Booking = Schemas["Booking"];
type Page<Item> = { items: Item[]; next_cursor: string | null };

const often = 30_000;

function usePages<Item, P extends Page<Item>>(
  key: string[],
  load: (cursor?: string) => Promise<P & Page<Item>>,
) {
  return useInfiniteQuery({
    queryKey: key,
    queryFn: ({ pageParam }) => load(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    refetchInterval: often,
  });
}

/** Requests that wait for an answer of the person who is signed in. */
export function usePending() {
  const { session } = useSession();
  const list = usePages(["visits", "pending"], (cursor) =>
    unwrap(session.api.GET("/employee/bookings/pending", { params: { query: { cursor } } })),
  );
  const visits = list.data?.pages.flatMap((page) => page.items) ?? [];
  const count = visits.length > 0 && `${visits.length}${list.hasNextPage ? "+" : ""}`;
  return { ...list, visits, count };
}

/** Approved visits ahead, or all visits from the latest on. */
export function useAgenda(which: "upcoming" | "past") {
  const { session } = useSession();
  const list = usePages(["visits", which], (cursor) => {
    const params = { query: { cursor } };
    return which === "upcoming"
      ? unwrap(session.api.GET("/employee/visitors/upcoming", { params }))
      : unwrap(session.api.GET("/employee/bookings", { params }));
  });
  return { ...list, visits: list.data?.pages.flatMap((page) => page.items) ?? [] };
}

export function useInside() {
  const { session } = useSession();
  return useQuery({
    queryKey: ["visits", "inside"],
    queryFn: () => unwrap(session.api.GET("/employee/visitors/inside")),
    refetchInterval: often,
  });
}

export function useVisit(id: string) {
  const { session } = useSession();
  return useQuery({
    queryKey: ["visits", id],
    queryFn: () => unwrap(session.api.GET("/employee/bookings/{id}", { params: { path: { id } } })),
    refetchInterval: often,
  });
}

export function useNotifications() {
  const { session } = useSession();
  return usePages(["notifications"], (cursor) =>
    unwrap(session.api.GET("/employee/notifications", { params: { query: { cursor } } })),
  );
}

/** Loads everything about visits again after a change. */
export function useVisitsChanged() {
  const queries = useQueryClient();
  return () => queries.invalidateQueries({ queryKey: ["visits"] });
}

/** Once somebody has come, the visit runs its course. */
export const changeable = (visit: Booking) =>
  (visit.status === "pending_approval" || visit.status === "approved") &&
  !visit.people.some((person) => person.checked_in_at);

/** Keeps the order of the list and starts a section whenever the day changes. */
export function byDay(visits: Booking[]) {
  const sections: { day: string; data: Booking[] }[] = [];
  for (const visit of visits) {
    const day = dayAt(visit.scheduled_start, visit.location.timezone);
    const last = sections.at(-1);
    if (last?.day === day) last.data.push(visit);
    else sections.push({ day, data: [visit] });
  }
  return sections;
}
