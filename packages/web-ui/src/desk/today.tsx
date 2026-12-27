"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowUpRight, CalendarClock, DoorOpen, Hourglass, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useState, type ReactNode } from "react";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Account,
  buttonLook,
  overdueFirst,
  Problem,
  Select,
  useCan,
  useMe,
  ListState,
  CountUp,
  SectionTitle,
} from "../index";

import { change } from "./compare";
import { InsideRow, LetOut } from "./inside";

/** What the desk has to know first: who comes, who waits, who is inside. `scan` says that
 * passes can be scanned in this app. */
export function Today({ scan = false, children }: { scan?: boolean; children?: ReactNode }) {
  const { session } = useSession();
  const me = useMe();
  const can = useCan();
  const [location, setLocation] = useState("");
  const query = { location_id: location || undefined };
  const locations = useQuery({
    queryKey: ["locations"],
    enabled: can("organization.read"),
    queryFn: () => unwrap(session.api.GET("/admin/locations")),
  });
  const numbers = useQuery({
    queryKey: ["today", location],
    enabled: can("booking.read"),
    queryFn: () => unwrap(session.api.GET("/reception/dashboard", { params: { query } })),
    refetchInterval: 20_000,
  });
  // It changes slowly. Without it the numbers of today are still worth showing.
  const weeks = useQuery({
    queryKey: ["weeks", location],
    enabled: can("booking.read"),
    queryFn: () =>
      unwrap(session.api.GET("/reception/dashboard/comparison", { params: { query } })),
    refetchInterval: 15 * 60_000,
  }).data;
  const inside = useQuery({
    queryKey: ["inside", location],
    enabled: can("gate.event.read"),
    queryFn: () => unwrap(session.api.GET("/gate/current-inside", { params: { query } })),
    refetchInterval: 20_000,
  });
  if (!me.data) return me.error ? <Problem error={me.error} /> : null;
  if (!can("booking.read") && !can("gate.event.read")) return <Account />;
  const places = locations.data?.items ?? [];
  const people = overdueFirst(inside.data?.items ?? []);
  const n = numbers.data;
  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <h1 className="text-3xl">Today</h1>
        <div className="flex flex-wrap gap-3">
          {can("emergency.read") && (
            <Link href="/emergency" className={buttonLook("quiet")}>
              Emergency register
            </Link>
          )}
          {scan && can("gate.scan") && (
            <Link href="/gate" className={buttonLook()}>
              Scan a pass
            </Link>
          )}
        </div>
      </div>
      {places.length > 1 && (
        <div className="mt-6 max-w-xs">
          <Select
            label="Location"
            value={location}
            onChange={(event) => setLocation(event.target.value)}
          >
            <option value="">All</option>
            {places.map((place) => (
              <option key={place.id} value={place.id}>
                {place.name}
              </option>
            ))}
          </Select>
        </div>
      )}
      <div className="mt-6">
        <Problem error={numbers.error ?? inside.error} />
      </div>
      {n && (
        <ul className="mt-2 grid gap-4 sm:grid-cols-3">
          <Count
            icon={CalendarClock}
            tile="sand"
            title="Expected"
            value={n.expected}
            text={n.expected === 1 ? "person can still come" : "people can still come"}
            href="/visits?status=approved"
            weeks={weeks?.expected}
            unit={["expected", "expected"]}
            note={n.identity_open > 0 ? `${n.identity_open} without an accepted document` : ""}
          />
          <Count
            icon={Hourglass}
            tile="sky"
            title="Waiting"
            value={n.unanswered}
            text={
              n.unanswered === 1 ? "request waits for an answer" : "requests wait for an answer"
            }
            href="/visits?status=pending_approval"
            weeks={weeks?.requests}
            unit={["request", "requests"]}
          />
          <Count
            icon={DoorOpen}
            tile="lilac"
            title="Inside"
            value={n.inside}
            text={n.inside === 1 ? "visitor is inside" : "visitors are inside"}
            href="#inside"
            weeks={weeks?.entries}
            unit={["visitor arrived", "visitors arrived"]}
            note={n.overdue > 0 ? `${n.overdue} should have left` : ""}
          />
        </ul>
      )}
      {children}
      {can("gate.event.read") && (
        <section aria-labelledby="inside" className="mt-10">
          <SectionTitle id="inside" icon={DoorOpen}>
            Inside now
          </SectionTitle>
          <ListState
            icon={DoorOpen}
            className="mt-3"
            loading={inside.isPending && "Loading visitors"}
            empty={inside.isSuccess && people.length === 0 && "No visitor is inside."}
          />
          {people.length > 0 && (
            <ul className="rows mt-3">
              {people.map((person) => (
                <InsideRow
                  key={person.visit_id}
                  person={person}
                  action={can("visitor.manual_checkout") && <LetOut person={person} />}
                />
              ))}
            </ul>
          )}
        </section>
      )}
    </>
  );
}

const tiles = { sand: "bg-sand", sky: "bg-sky", lilac: "bg-lilac" };

function Count({
  icon: Icon,
  tile,
  title,
  value,
  text,
  href,
  note,
  weeks,
  unit,
}: {
  icon: LucideIcon;
  tile: keyof typeof tiles;
  title: string;
  value: number;
  text: string;
  href: string;
  note?: string;
  weeks?: { recent: number; before: number | null };
  /** What was counted in the weeks: one, and several. */
  unit: [one: string, several: string];
}) {
  const difference = weeks && change(weeks.recent, weeks.before);
  return (
    <li
      className={`group relative flex flex-col rounded-3xl p-4 has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent sm:min-h-44 ${tiles[tile]}`}
    >
      <div aria-hidden className="flex items-center gap-3">
        <span className={circle}>
          <Icon className="size-5" />
        </span>
        <span className="flex-1 text-lg">{title}</span>
        <span className={`${circle} transition-transform motion-safe:group-hover:scale-110`}>
          <ArrowUpRight className="size-5" />
        </span>
      </div>
      <Link href={href} className="px-1 pt-5 outline-none after:absolute after:inset-0">
        <span className="block text-4xl font-medium">
          <CountUp value={value} />
        </span>{" "}
        <span>{text}</span>
      </Link>
      {note && (
        <p className="mt-2 w-fit rounded-full bg-card px-3 py-0.5 text-sm font-medium">{note}</p>
      )}
      {weeks && (weeks.recent > 0 || Boolean(weeks.before)) && (
        <div className="mt-auto pt-3">
          <p className="border-t border-ink/15 px-1 pt-3 text-sm">
            {difference && (
              <span className="mr-2 inline-block rounded-full bg-card/50 px-2 font-medium tabular-nums">
                {difference}
              </span>
            )}
            {weeks.recent} {unit[weeks.recent === 1 ? 0 : 1]} in the last 4 weeks
            {weeks.before !== null && (
              <span className="mt-1 block">{weeks.before} in the 4 weeks before</span>
            )}
          </p>
        </div>
      )}
    </li>
  );
}

const circle = "flex size-10 shrink-0 items-center justify-center rounded-full bg-card/50";
