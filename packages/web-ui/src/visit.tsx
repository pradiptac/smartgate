"use client";

import { ApiError, type Schemas } from "@gatepass/api-client";
import { useWords } from "@gatepass/language/react";
import {
  fromInstant,
  readTimes,
  sameClock,
  todayAt,
  visitStates,
  visitTime,
  zoneName,
} from "@gatepass/visits";

import { Button, Field, Problem } from "./controls";
import { useForm } from "./use-action";

type Booking = Schemas["Booking"];

export function VisitState({ status }: { status: Schemas["BookingStatus"] }) {
  const look = {
    pending_approval: "border-strap bg-strap/20",
    approved: "border-green bg-green-soft text-green-dark",
    completed: "border-green bg-green-soft text-green-dark",
    rejected: "border-danger bg-danger-soft text-danger",
    cancelled: "border-line bg-concrete text-muted",
    expired: "border-line bg-concrete text-muted",
    no_show: "border-line bg-concrete text-muted",
  }[status];
  return (
    <span className={`inline-block rounded-md border px-2 py-0.5 text-sm font-semibold ${look}`}>
      {visitStates[status]}
    </span>
  );
}

/** What a request asks for, if the visit was approved or requested for another time before. */
export function MovedFrom({ visit }: { visit: Booking }) {
  const moved = visit.request?.moved;
  if (!moved) return null;
  return (
    <p className="rounded-lg border-l-4 border-strap bg-strap/15 px-3 py-2">
      {moved.by === "visitor" ? "The visitor" : "Reception"} asks to move it from{" "}
      {visitTime(moved.from_start, moved.from_end, visit.location.timezone)}
      {moved.reason && `: ${moved.reason}`}
    </p>
  );
}

const problemsOf = (error: Error | null) => (error instanceof ApiError ? error.fields : {});

/** The fields for one day and two times, as clocks show them at the location. */
export function TimeFields({
  start,
  end,
  zone,
  error,
}: {
  start?: string;
  end?: string;
  /** Known only after a location was chosen. */
  zone?: string;
  error: Error | null;
}) {
  const words = useWords();
  const { t } = words;
  const problems = problemsOf(error);
  const from = start && zone ? fromInstant(start, zone) : undefined;
  const to = end && zone ? fromInstant(end, zone) : undefined;
  const elsewhere = zone && !sameClock(zone, Intl.DateTimeFormat().resolvedOptions().timeZone);
  return (
    <fieldset className="grid gap-5">
      <legend className="sr-only">{t("Time of the visit")}</legend>
      <Field
        label={t("Day")}
        name="day"
        type="date"
        min={todayAt(zone ?? "UTC")}
        defaultValue={from?.day}
        problem={problems.scheduled_start}
      />
      <div className="grid grid-cols-2 gap-4">
        <Field label={t("From")} name="from" type="time" defaultValue={from?.time} />
        <Field
          label={t("Until")}
          name="until"
          type="time"
          defaultValue={to?.time}
          problem={problems.scheduled_end}
        />
      </div>
      {elsewhere && (
        <p className="-mt-3 text-sm text-muted">
          {t("These are times at the location ({zone}), not where you are.", {
            zone: zoneName(zone, words),
          })}
        </p>
      )}
    </fieldset>
  );
}

/** Asks for another time. `note` says what happens next. */
export function MoveForm({
  visit,
  note,
  send,
}: {
  visit: Pick<Booking, "scheduled_start" | "scheduled_end"> & { location: { timezone: string } };
  note: string;
  send: (body: Schemas["Reschedule"]) => Promise<void>;
}) {
  const { t } = useWords();
  const zone = visit.location.timezone;
  const form = useForm(async (values) => {
    await send({ ...readTimes(values, zone), reason: values.reason || null });
  });
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      <p>{note}</p>
      <TimeFields
        start={visit.scheduled_start}
        end={visit.scheduled_end}
        zone={zone}
        error={form.error}
      />
      <Field
        label={t("Reason (optional)")}
        name="reason"
        maxLength={300}
        autoComplete="off"
        problem={problemsOf(form.error).reason}
      />
      <div>
        <Button type="submit" busy={form.busy}>
          {t("Move visit")}
        </Button>
      </div>
    </form>
  );
}

/** Asks for a remark and does what the button says. */
export function RemarkForm({
  label,
  hint,
  action,
  required = false,
  send,
}: {
  label: string;
  hint?: string;
  action: string;
  required?: boolean;
  send: (text: string | null) => Promise<void>;
}) {
  const form = useForm(({ text }) => send(text || null));
  const problems = problemsOf(form.error);
  return (
    <form noValidate={!required} onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      <Field
        label={label}
        hint={hint}
        name="text"
        maxLength={300}
        autoComplete="off"
        autoFocus
        required={required}
        problem={problems.comment ?? problems.reason}
      />
      <div>
        <Button type="submit" busy={form.busy}>
          {action}
        </Button>
      </div>
    </form>
  );
}
