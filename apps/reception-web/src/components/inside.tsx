"use client";

import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState, type ReactNode } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Dialog,
  momentAt,
  Problem,
  Select,
  TextArea,
  timeAt,
  todayAt,
  fromInstant,
  useCan,
  useForm,
} from "@gatepass/web-ui";

import { useStations } from "./stations";
import { Portrait } from "./visitors";

export type Inside = Schemas["InsideVisitor"];

/** The time alone if it is today, and otherwise with the day. */
const shortTime = (at: string, zone: string) =>
  fromInstant(at, zone).day === todayAt(zone) ? timeAt(at, zone) : momentAt(at, zone);

export const cameAt = (person: Inside) => shortTime(person.checked_in_at, person.timezone);

/** Those who should have left stand first. */
export const overdueFirst = (people: Inside[]) =>
  [...people].sort((a, b) => Number(b.overdue) - Number(a.overdue));

/** A signed address of a photo is new in every answer. This keeps the one that has loaded. */
export function Face({
  person,
  className,
}: {
  person: { full_name: string; photo_url: string | null };
  className: string;
}) {
  const [kept, setKept] = useState(person.photo_url);
  if (!kept && person.photo_url) setKept(person.photo_url);
  return <Portrait visitor={{ ...person, photo_url: kept }} className={className} />;
}

export function InsideRow({ person, action }: { person: Inside; action?: ReactNode }) {
  const can = useCan();
  return (
    <li
      className={`relative flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 ${person.overdue ? "bg-strap/15" : ""}`}
    >
      <Face person={person} className="size-12 text-base" />
      <div className="min-w-0 flex-1 basis-56">
        <p className="font-semibold">
          {can("booking.read") ? (
            <Link
              href={`/visits/${person.booking_id}`}
              className="underline-offset-4 hover:underline"
            >
              {person.full_name}
            </Link>
          ) : (
            person.full_name
          )}
        </p>
        <p className="text-sm text-muted">
          {[person.organization, `visits ${person.meeting_person}`, person.location_name]
            .filter(Boolean)
            .join(", ")}
        </p>
      </div>
      <p className="text-sm sm:text-right">
        In since {cameAt(person)}
        <span className={`block ${person.overdue ? "font-semibold" : "text-muted"}`}>
          {person.overdue ? "Should have left by " : "Leaves by "}
          {shortTime(person.scheduled_end, person.timezone)}
        </span>
      </p>
      {action}
    </li>
  );
}

/** Records that somebody has left who was not scanned on the way out. */
export function LetOut({ person }: { person: Inside }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button look="quiet" onClick={() => setOpen(true)}>
        Record exit<span className="sr-only"> of {person.full_name}</span>
      </Button>
      {open && (
        <Dialog title={`${person.full_name} has left?`} onClose={() => setOpen(false)}>
          <LetOutForm person={person} onDone={() => setOpen(false)} />
        </Dialog>
      )}
    </>
  );
}

function LetOutForm({ person, onDone }: { person: Inside; onDone: () => void }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const stations = useStations();
  const [key] = useState(() => crypto.randomUUID());
  const gates = (stations.data?.items ?? []).filter(
    (gate) => gate.location_id === person.location_id && gate.gate_type !== "entry",
  );
  const form = useForm(async ({ gate_id = "", reason = "" }) => {
    await unwrap(
      session.api.POST("/gate/manual-exception", {
        params: { header: { "Idempotency-Key": key } },
        body: { gate_id, direction: "exit", visit_id: person.visit_id, reason },
      }),
    );
    await refreshInside(queries);
    onDone();
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error ?? stations.error} />
      <p>
        Do this only if you know that they are out of the building. The emergency register will no
        longer list them.
      </p>
      <Select label="Gate" name="gate_id">
        {gates.map((gate) => (
          <option key={gate.id} value={gate.id}>
            {gate.name}
          </option>
        ))}
      </Select>
      <TextArea
        label="How do you know, and why was there no scan?"
        hint="It is kept with your name."
        name="reason"
        rows={3}
        maxLength={300}
        required
        problem={problems.reason}
      />
      <div>
        <Button type="submit" busy={form.busy || !stations.data}>
          Record exit
        </Button>
      </div>
    </form>
  );
}

/** Everything on screen that changes when somebody comes or goes. */
export const refreshInside = (queries: ReturnType<typeof useQueryClient>) =>
  Promise.all(
    ["inside", "today", "register", "gate-events", "visits"].map((name) =>
      queries.invalidateQueries({ queryKey: [name] }),
    ),
  );
