"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState, type ReactNode } from "react";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Account, buttonLook, Problem, Select, useCan, useMe } from "../index";

import { InsideRow, LetOut, overdueFirst } from "./inside";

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
        <h1 className="text-4xl">Today</h1>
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
        <ul className="mt-2 grid gap-px overflow-hidden rounded-lg border border-line bg-line sm:grid-cols-3">
          <Count
            value={n.expected}
            text={n.expected === 1 ? "person can still come" : "people can still come"}
            href="/visits?status=approved"
            note={n.identity_open > 0 ? `${n.identity_open} without an accepted document` : ""}
          />
          <Count
            value={n.unanswered}
            text={
              n.unanswered === 1 ? "request waits for an answer" : "requests wait for an answer"
            }
            href="/visits?status=pending_approval"
          />
          <Count
            value={n.inside}
            text={n.inside === 1 ? "visitor is inside" : "visitors are inside"}
            href="#inside"
            note={n.overdue > 0 ? `${n.overdue} should have left` : ""}
          />
        </ul>
      )}
      {children}
      {can("gate.event.read") && (
        <section aria-labelledby="inside" className="mt-12">
          <h2 id="inside" className="text-2xl">
            Inside now
          </h2>
          <p role="status" className="mt-2 text-muted">
            {inside.isPending && "Loading visitors"}
            {inside.isSuccess && people.length === 0 && "No visitor is inside."}
          </p>
          {people.length > 0 && (
            <ul className="mt-3 divide-y divide-line border-y border-line bg-card">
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
  value,
  text,
  href,
  note,
}: {
  value: number;
  text: string;
  href: string;
  note?: string;
}) {
  return (
    <li className="relative bg-card px-4 py-4 hover:bg-green-soft">
      <Link
        href={href}
        className="flex items-baseline gap-3 underline-offset-4 after:absolute after:inset-0 hover:underline"
      >
        <span className="text-4xl font-semibold tabular-nums">{value}</span> {text}
      </Link>
      {note && (
        <p className="mt-2 w-fit rounded-md border border-strap bg-strap/20 px-2 py-0.5 text-sm font-semibold">
          {note}
        </p>
      )}
    </li>
  );
}
