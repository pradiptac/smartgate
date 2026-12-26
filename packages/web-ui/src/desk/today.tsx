"use client";

import { useQuery } from "@tanstack/react-query";
import { DoorOpen, CalendarClock, Hourglass, type LucideIcon } from "lucide-react";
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
  Badge,
  CountUp,
} from "../index";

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
            value={n.expected}
            text={n.expected === 1 ? "person can still come" : "people can still come"}
            href="/visits?status=approved"
            note={n.identity_open > 0 ? `${n.identity_open} without an accepted document` : ""}
          />
          <Count
            icon={Hourglass}
            value={n.unanswered}
            text={
              n.unanswered === 1 ? "request waits for an answer" : "requests wait for an answer"
            }
            href="/visits?status=pending_approval"
          />
          <Count
            icon={DoorOpen}
            value={n.inside}
            text={n.inside === 1 ? "visitor is inside" : "visitors are inside"}
            href="#inside"
            note={n.overdue > 0 ? `${n.overdue} should have left` : ""}
          />
        </ul>
      )}
      {children}
      {can("gate.event.read") && (
        <section aria-labelledby="inside" className="mt-10">
          <h2 id="inside" className="text-xl">
            Inside now
          </h2>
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

function Count({
  icon: Icon,
  value,
  text,
  href,
  note,
}: {
  icon: LucideIcon;
  value: number;
  text: string;
  href: string;
  note?: string;
}) {
  return (
    <li className="panel relative flex flex-col gap-3 transition-colors hover:border-green has-focus-visible:outline-3 has-focus-visible:outline-green">
      <Icon aria-hidden className="absolute top-5 right-5 size-6 text-green sm:top-6 sm:right-6" />
      <Link
        href={href}
        className="outline-none after:absolute after:inset-0 max-sm:flex max-sm:items-baseline max-sm:gap-3 sm:block"
      >
        <span className="text-4xl font-semibold sm:block sm:text-5xl">
          <CountUp value={value} />
        </span>{" "}
        <span className="sm:mt-1 sm:block">{text}</span>
      </Link>
      {note && <Badge tone="wait">{note}</Badge>}
    </li>
  );
}
