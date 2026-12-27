"use client";

import { keepPreviousData, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { CalendarDays } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Field,
  Problem,
  SearchField,
  Select,
  timeAt,
  todayAt,
  toInstant,
  useFilters,
  visitorNames,
  VisitState,
  visitStates,
  visitTime,
  ListState,
  SectionTitle,
} from "../index";

type Booking = Schemas["Booking"];

const ownZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

/** The visits of one day at the caller's locations, in order of arrival. */
export function Visits() {
  const { session } = useSession();
  const filters = useFilters();
  const day = filters.get("day") || todayAt(ownZone());
  const search = filters.get("search");
  const status = filters.get("status") as Booking["status"] | "";
  const locationId = filters.get("location");
  const locations = useQuery({
    queryKey: ["locations"],
    queryFn: () => unwrap(session.api.GET("/admin/locations")),
  });
  const places = locations.data?.items ?? [];
  const from = toInstant(day, "00:00", ownZone());
  const list = useInfiniteQuery({
    queryKey: ["visits", { day, search, status, locationId }],
    enabled: Boolean(from),
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/reception/bookings", {
          params: {
            query: {
              from,
              to: new Date(Date.parse(from!) + 86_400_000).toISOString(),
              search: search || undefined,
              status: status || undefined,
              location_id: locationId || undefined,
              cursor: pageParam,
            },
          },
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
    refetchInterval: 30_000,
  });
  const visits = list.data?.pages.flatMap((page) => page.items) ?? [];
  const filtered = Boolean(search || status || locationId);
  return (
    <>
      <h1 className="text-3xl">Visits</h1>
      <search className="mt-8 grid items-end gap-4 sm:grid-cols-2 lg:grid-cols-[1fr_2fr_1fr_1fr]">
        <Field
          label="Day"
          type="date"
          value={day}
          onChange={(event) => filters.set("day", event.target.value)}
        />
        <SearchField
          label="Name, mobile number, email or pass number"
          value={search}
          onChange={(value) => filters.set("search", value)}
        />
        <Select
          label="Status"
          value={status}
          onChange={(event) => filters.set("status", event.target.value)}
        >
          <option value="">Any</option>
          {Object.entries(visitStates).map(([value, name]) => (
            <option key={value} value={value}>
              {name}
            </option>
          ))}
        </Select>
        {places.length > 1 && (
          <Select
            label="Location"
            value={locationId}
            onChange={(event) => filters.set("location", event.target.value)}
          >
            <option value="">All</option>
            {places.map((place) => (
              <option key={place.id} value={place.id}>
                {place.name}
              </option>
            ))}
          </Select>
        )}
      </search>
      <div className="mt-6">
        <Problem error={list.error} />
      </div>
      <ListState
        icon={CalendarDays}
        loading={list.isLoading && "Loading visits"}
        empty={
          list.isSuccess &&
          visits.length === 0 &&
          (filtered
            ? "No visit on this day matches. Try fewer filters."
            : "No visits on this day. To add one, open or register the visitor and start a visit.")
        }
      />
      {visits.length > 0 && (
        <ul className="rows mt-2">
          {visits.map((visit) => (
            <VisitRow
              key={visit.id}
              visit={visit}
              time={
                <>
                  {timeAt(visit.scheduled_start, visit.location.timezone)}
                  <span className="text-sm text-muted sm:block">
                    {" "}
                    until {timeAt(visit.scheduled_end, visit.location.timezone)}
                  </span>
                </>
              }
              note={places.length > 1 ? visit.location.name : undefined}
            />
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

function VisitRow({ visit, time, note }: { visit: Booking; time: ReactNode; note?: string }) {
  const unchecked = visit.people.some((p) => p.identity_status === "pending");
  const refused = visit.people.some((p) => p.identity_status === "rejected");
  const open = visit.status === "pending_approval" || visit.status === "approved";
  const inside = visit.people.filter((p) => p.checked_in_at && !p.checked_out_at).length;
  return (
    <li className="relative flex flex-wrap items-start gap-x-6 gap-y-2 px-4 py-3 hover:bg-accent-soft/60">
      <div className="shrink-0 tabular-nums max-sm:w-full sm:w-28">{time}</div>
      <div className="min-w-0 flex-1 basis-56">
        <Link
          href={`/visits/${visit.id}`}
          className="font-semibold underline-offset-4 after:absolute after:inset-0 hover:underline"
        >
          {visitorNames(visit)}
        </Link>
        <p className="text-sm text-muted">
          {[visit.organization, `meets ${visit.meeting_person.full_name}`, note]
            .filter(Boolean)
            .join(", ")}
        </p>
      </div>
      <div className="text-sm max-sm:[&>span]:absolute max-sm:[&>span]:top-2.5 max-sm:[&>span]:right-4 sm:flex sm:flex-col sm:items-end">
        <VisitState status={visit.status} />
        {inside > 0 && (
          <p className="mt-1 font-semibold text-accent">
            {visit.people.length === 1 ? "Inside" : `${inside} of ${visit.people.length} inside`}
          </p>
        )}
        {open && refused && <p className="mt-1.5 text-danger">Document rejected</p>}
        {open && !refused && unchecked && <p className="mt-1">Identity not checked yet</p>}
      </div>
    </li>
  );
}

/** The visits of one person, the latest first. */
export function VisitsOf({ visitorId }: { visitorId: string }) {
  const { session } = useSession();
  const list = useQuery({
    queryKey: ["visits", { visitorId }],
    queryFn: () =>
      unwrap(
        session.api.GET("/reception/bookings", {
          params: { query: { visitor_id: visitorId, order: "newest" } },
        }),
      ),
  });
  const visits = list.data?.items ?? [];
  return (
    <section aria-labelledby="visits" className="mt-10">
      <SectionTitle id="visits" icon={CalendarDays}>
        Visits
      </SectionTitle>
      <Problem error={list.error} />
      <ListState
        icon={CalendarDays}
        className="mt-3"
        loading={list.isPending && "Loading visits"}
        empty={list.isSuccess && visits.length === 0 && "No visits yet."}
      />
      {visits.length > 0 && (
        <ul className="rows mt-3">
          {visits.map((visit) => (
            <li
              key={visit.id}
              className="relative flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3 hover:bg-accent-soft/60"
            >
              <div>
                <Link
                  href={`/visits/${visit.id}`}
                  className="font-semibold underline-offset-4 after:absolute after:inset-0 hover:underline"
                >
                  {visitTime(visit.scheduled_start, visit.scheduled_end, visit.location.timezone)}
                </Link>
                <p className="text-sm text-muted">
                  Meets {visit.meeting_person.full_name} at {visit.location.name}
                </p>
              </div>
              <VisitState status={visit.status} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
