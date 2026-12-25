"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useRef, useState } from "react";

import { ApiError, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Field,
  PersonPicker,
  Problem,
  readTimes,
  Select,
  TimeFields,
  todayAt,
  useForm,
  type Person,
} from "@gatepass/web-ui";

/** Books a registered visitor: somebody at the desk, or somebody who called. */
export function StartVisit({ visitorId }: { visitorId: string }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const router = useRouter();
  const [when, setWhen] = useState<"now" | "later">("now");
  const [host, setHost] = useState<Person>();
  const [chosen, setChosen] = useState("");
  const [companions, setCompanions] = useState<number[]>([]);
  // One key for each form, so that a second click after a lost answer changes nothing.
  const attempt = useRef<{ body: string; key: string }>(undefined);
  const visitor = useQuery({
    queryKey: ["visitor", visitorId],
    queryFn: () =>
      unwrap(session.api.GET("/reception/visitors/{id}", { params: { path: { id: visitorId } } })),
  });
  const locations = useQuery({
    queryKey: ["locations"],
    queryFn: () => unwrap(session.api.GET("/admin/locations")),
  });
  const categories = useQuery({
    queryKey: ["visit-categories"],
    queryFn: () => unwrap(session.api.GET("/reception/visit-categories")),
  });
  const open = locations.data?.items.filter((l) => l.status === "active") ?? [];
  const location = open.length === 1 ? open[0] : open.find((l) => l.id === chosen);
  const search = useCallback(
    async (text: string) => {
      const query = { search: text, status: "active" as const };
      const { items, next_cursor } = await unwrap(
        session.api.GET("/admin/employees", { params: { query } }),
      );
      const people = items.slice(0, 8).map((e) => ({
        id: e.id,
        full_name: e.full_name,
        detail: [e.designation, e.department_name].filter(Boolean).join(", "),
      }));
      return { people, more: items.length > 8 || next_cursor !== null };
    },
    [session],
  );
  const form = useForm(async (values) => {
    const missing: Record<string, string> = {};
    if (!location) missing.location_id = "Choose a location.";
    if (!host) missing.meeting_employee_id = "Choose the person from the list.";
    if (!values.purpose) missing.purpose = "Say what the visit is about.";
    const zone = location?.timezone ?? "UTC";
    let times = {};
    try {
      times =
        when === "later"
          ? readTimes(values, zone)
          : {
              scheduled_end: readTimes(
                { day: todayAt(zone), from: "00:00", until: values.end ?? "" },
                zone,
              ).scheduled_end,
            };
    } catch (error) {
      Object.assign(missing, (error as ApiError).fields);
    }
    if (Object.keys(missing).length > 0) {
      throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", missing);
    }
    const body = {
      visitor_id: visitorId,
      location_id: location!.id,
      meeting_employee_id: host!.id,
      category_id: values.category || null,
      purpose: values.purpose!,
      companions: companions.map((n) => ({ full_name: values[`companion-${n}`] ?? "" })),
      ...(times as { scheduled_end: string }),
    };
    const text = JSON.stringify(body);
    if (attempt.current?.body !== text) {
      attempt.current = { body: text, key: crypto.randomUUID() };
    }
    const { id } = await unwrap(
      session.api.POST("/reception/walk-ins", {
        params: { header: { "Idempotency-Key": attempt.current.key } },
        body,
      }),
    );
    await queries.invalidateQueries({ queryKey: ["visits"] });
    router.push(`/visits/${id}`);
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <>
      <Link
        href={`/visitors/${visitorId}`}
        className="inline-flex min-h-11 items-center text-green underline"
      >
        Back to the visitor
      </Link>
      <h1 className="mt-1 mb-8 text-4xl">
        {visitor.data ? `A visit of ${visitor.data.full_name}` : "Start a visit"}
      </h1>
      <Problem error={visitor.error ?? locations.error} />
      {locations.data && (
        <form noValidate onSubmit={form.onSubmit} className="grid max-w-xl gap-5">
          <Problem error={form.error} />
          <fieldset className="flex flex-wrap gap-2">
            <legend className="mb-1.5 font-semibold">When</legend>
            {(["now", "later"] as const).map((option) => (
              <label
                key={option}
                className="flex min-h-11 items-center gap-2 rounded-lg border border-muted bg-card px-3 has-checked:border-green has-checked:bg-green-soft has-focus-visible:outline-3 has-focus-visible:outline-green"
              >
                <input
                  type="radio"
                  name="when"
                  className="size-4 accent-green"
                  checked={when === option}
                  onChange={() => setWhen(option)}
                />
                {option === "now" ? "The visitor is here now" : "At another time"}
              </label>
            ))}
          </fieldset>
          {open.length > 1 && (
            <Select
              label="Location"
              value={chosen}
              onChange={(event) => setChosen(event.target.value)}
              problem={problems.location_id}
            >
              <option value="">Choose a location</option>
              {open.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.name}
                </option>
              ))}
            </Select>
          )}
          <PersonPicker
            label="Person to meet"
            value={host}
            onChange={setHost}
            search={search}
            problem={problems.meeting_employee_id}
          />
          {when === "now" ? (
            <Field
              label="Until about"
              name="end"
              type="time"
              problem={problems.scheduled_end}
              className="max-w-40"
            />
          ) : (
            <TimeFields zone={location?.timezone} error={form.error} />
          )}
          {Boolean(categories.data?.items.length) && (
            <Select label="Type of visit" name="category" defaultValue="">
              <option value="">General visit</option>
              {categories.data?.items.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          )}
          <Field
            label="Purpose"
            name="purpose"
            maxLength={200}
            autoComplete="off"
            problem={problems.purpose}
          />
          {companions.map((n, i) => (
            <div key={n} className="flex items-end gap-3">
              <div className="flex-1">
                <Field
                  label={`Person ${i + 2}`}
                  name={`companion-${n}`}
                  autoComplete="off"
                  autoFocus
                />
              </div>
              <Button
                look="quiet"
                onClick={() => setCompanions(companions.filter((other) => other !== n))}
              >
                Remove<span className="sr-only"> person {i + 2}</span>
              </Button>
            </div>
          ))}
          {problems.companions && <p className="text-sm text-danger">{problems.companions}</p>}
          <div className="flex flex-wrap gap-3">
            <Button type="submit" busy={form.busy}>
              Ask for approval
            </Button>
            {companions.length < 10 && (
              <Button
                look="quiet"
                onClick={() => setCompanions([...companions, (companions.at(-1) ?? 0) + 1])}
              >
                Add someone who comes along
              </Button>
            )}
          </div>
        </form>
      )}
    </>
  );
}
