"use client";

import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { Activity } from "lucide-react";
import Link from "next/link";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  gateName,
  momentAt,
  Problem,
  Select,
  useCan,
  useFilters,
  whatHappened,
  ListState,
} from "../index";

import { useStations } from "./stations";

type Event = Schemas["GateEvent"];

/** Everything that happened at the gates, refused scans included. */
export function GateActivity() {
  const { session } = useSession();
  const can = useCan();
  const filters = useFilters();
  const stations = useStations();
  const gate = filters.get("gate");
  const type = filters.get("type") as Event["event_type"] | "";
  const list = useInfiniteQuery({
    queryKey: ["gate-events", { gate, type }],
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/gate/events", {
          params: {
            query: { gate_id: gate || undefined, type: type || undefined, cursor: pageParam },
          },
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
    refetchInterval: 20_000,
  });
  const events = list.data?.pages.flatMap((page) => page.items) ?? [];
  const gates = stations.data?.items ?? [];
  return (
    <>
      <search className="mt-8 grid max-w-xl items-end gap-4 sm:grid-cols-2">
        <Select
          label="What happened"
          value={type}
          onChange={(event) => filters.set("type", event.target.value)}
        >
          <option value="">Anything</option>
          <option value="entry">Came in</option>
          <option value="exit">Went out</option>
          <option value="denied">Refused</option>
          <option value="manual_exception">Without a scan</option>
        </Select>
        {gates.length > 1 && (
          <Select
            label="Gate"
            value={gate}
            onChange={(event) => filters.set("gate", event.target.value)}
          >
            <option value="">All</option>
            {gates.map((one) => (
              <option key={one.id} value={one.id}>
                {gateName(one, gates)}
              </option>
            ))}
          </Select>
        )}
      </search>
      <div className="mt-6">
        <Problem error={list.error} />
      </div>
      <ListState
        icon={Activity}
        loading={list.isLoading && "Loading activity"}
        empty={
          list.isSuccess &&
          events.length === 0 &&
          (gate || type ? "Nothing matches. Try fewer filters." : "Nothing has happened yet.")
        }
      />
      {events.length > 0 && (
        <ul className="rows mt-2">
          {events.map((event) => (
            <li key={event.id} className="flex flex-wrap gap-x-6 gap-y-1 px-4 py-3">
              <p className="w-40 shrink-0 text-sm tabular-nums">
                {momentAt(event.at, event.timezone)}
              </p>
              <div className="min-w-0 flex-1 basis-72">
                <p>
                  <span
                    className={`font-semibold ${event.event_type === "denied" ? "text-danger" : ""}`}
                  >
                    {whatHappened(event)}
                  </span>
                  {": "}
                  {event.booking_id && can("booking.read") ? (
                    <Link
                      href={`/visits/${event.booking_id}`}
                      className="underline underline-offset-4"
                    >
                      {event.full_name}
                    </Link>
                  ) : (
                    (event.full_name ?? "somebody unknown")
                  )}
                </p>
                {event.message && <p className="text-sm">{event.message}</p>}
                {event.reason && <p className="text-sm">Reason: {event.reason}</p>}
              </div>
              <p className="text-sm text-muted sm:w-56 sm:text-right">
                {event.gate_name}, {event.location_name}
                <span className="block">
                  {event.operator}
                  {event.device && `, ${event.device}`}
                </span>
              </p>
            </li>
          ))}
        </ul>
      )}
      {list.hasNextPage && (
        <div className="mt-5">
          <Button
            look="quiet"
            busy={list.isFetchingNextPage}
            onClick={() => void list.fetchNextPage()}
          >
            Show more
          </Button>
        </div>
      )}
    </>
  );
}
