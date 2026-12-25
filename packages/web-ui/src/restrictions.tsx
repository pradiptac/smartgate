"use client";

import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

import { Button, Checkbox, Dialog, Field, Problem, Select, TextArea } from "./controls";
import { useAction, useForm } from "./use-action";

type Restriction = Schemas["Restriction"];

export const restrictionTypes: Record<Schemas["RestrictionType"], string> = {
  blocked: "Not allowed in",
  watch: "Call a supervisor first",
};

const day = (time: string) => new Date(time).toLocaleDateString(undefined, { dateStyle: "medium" });

/** The restriction list, or the entries about one visitor. */
export function Restrictions({ visitor }: { visitor?: { id: string; full_name: string } }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const [past, setPast] = useState(false);
  const [open, setOpen] = useState<"add" | Restriction>();
  const [withdrawn, setWithdrawn] = useState<number>();
  const list = useInfiniteQuery({
    queryKey: ["restrictions", { visitor: visitor?.id, past }],
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/admin/restrictions", {
          params: { query: { visitor_id: visitor?.id, include_past: past, cursor: pageParam } },
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const entries = list.data?.pages.flatMap((page) => page.items) ?? [];
  const changed = async () => {
    setOpen(undefined);
    await Promise.all(
      ["restrictions", "visitor", "visitors", "visits"].map((name) =>
        queries.invalidateQueries({ queryKey: [name] }),
      ),
    );
  };
  return (
    <>
      <div className="mt-4 flex flex-wrap items-center gap-x-8 gap-y-2">
        <Button look={visitor ? "quiet" : "primary"} onClick={() => setOpen("add")}>
          Add restriction
        </Button>
        <Checkbox
          label="Show past entries"
          checked={past}
          onChange={(event) => setPast(event.target.checked)}
        />
      </div>
      <Problem error={list.error} />
      <p role="status" className="mt-2 text-muted">
        {list.isPending && "Loading restrictions"}
        {list.isSuccess &&
          entries.length === 0 &&
          (visitor ? "There is no restriction." : "Nobody is on the list.")}
        {withdrawn !== undefined &&
          entries.length > 0 &&
          (withdrawn === 0
            ? "Added. There was no pass to withdraw."
            : `Added. ${withdrawn === 1 ? "1 pass was" : `${withdrawn} passes were`} withdrawn.`)}
      </p>
      {entries.length > 0 && (
        <ul className="mt-3 divide-y divide-line border-y border-line bg-card">
          {entries.map((entry) => {
            const over =
              entry.lifted_at ?? (entry.ends_at && new Date(entry.ends_at) <= new Date());
            const who = entry.full_name ?? entry.contact ?? "";
            return (
              <li key={entry.id} className="flex flex-wrap items-start gap-x-6 gap-y-3 px-4 py-3">
                <div className="min-w-0 flex-1 basis-72">
                  {!visitor && <p className="font-semibold break-words">{who}</p>}
                  <p className="break-words">{entry.reason}</p>
                  <p className="text-sm text-muted">
                    Added by {entry.created_by} on {day(entry.created_at)}
                    {entry.ends_at && !entry.lifted_at && `, until ${day(entry.ends_at)}`}
                    {entry.lifted_at && `, lifted by ${entry.lifted_by} on ${day(entry.lifted_at)}`}
                  </p>
                </div>
                <span
                  className={`rounded-md border px-2 py-0.5 text-sm font-semibold ${
                    over
                      ? "border-line bg-concrete text-muted"
                      : entry.type === "blocked"
                        ? "border-danger bg-danger-soft text-danger"
                        : "border-strap bg-strap/20"
                  }`}
                >
                  {over ? "Ended" : restrictionTypes[entry.type]}
                </span>
                {!over && (
                  <Button look="quiet" onClick={() => setOpen(entry)}>
                    Lift
                    <span className="sr-only"> the restriction of {visitor?.full_name ?? who}</span>
                  </Button>
                )}
              </li>
            );
          })}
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
      {open === "add" && (
        <Dialog
          title={visitor ? `Restrict ${visitor.full_name}` : "Restrict somebody"}
          onClose={() => setOpen(undefined)}
        >
          <Restrict
            visitorId={visitor?.id}
            onDone={async (count) => {
              setWithdrawn(count);
              await changed();
            }}
          />
        </Dialog>
      )}
      {open && open !== "add" && (
        <Dialog title="Lift this restriction?" onClose={() => setOpen(undefined)}>
          <Lift
            entry={open}
            onDone={async () => {
              setWithdrawn(undefined);
              await changed();
            }}
          />
        </Dialog>
      )}
    </>
  );
}

function Restrict({
  visitorId,
  onDone,
}: {
  visitorId?: string;
  onDone: (withdrawn: number | undefined) => Promise<void>;
}) {
  const { session } = useSession();
  const [type, setType] = useState<Schemas["RestrictionType"]>("blocked");
  const form = useForm(async ({ contact = "", reason = "", until = "" }) => {
    const { passes_withdrawn } = await unwrap(
      session.api.POST("/admin/restrictions", {
        body: {
          type,
          reason,
          visitor_id: visitorId,
          [contact.includes("@") ? "email" : "mobile"]: contact || undefined,
          // The restriction holds through the last day.
          ends_at: until ? new Date(`${until}T23:59:59`).toISOString() : undefined,
        },
      }),
    );
    await onDone(type === "blocked" ? passes_withdrawn : undefined);
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      {!visitorId && (
        <Field
          label="Mobile number or email"
          hint="It finds everybody who gives this contact, also somebody who has never been here."
          name="contact"
          autoComplete="off"
          problem={
            problems.mobile ??
            problems.email ??
            (problems.visitor_id && "Enter one mobile number or email address.")
          }
        />
      )}
      <Select
        label="What happens"
        value={type}
        onChange={(event) => setType(event.target.value as typeof type)}
        hint={
          type === "blocked"
            ? "They can't book or come in, and passes they have stop working."
            : "They can come in, but the gate is told to call a supervisor first."
        }
      >
        <option value="blocked">{restrictionTypes.blocked}</option>
        <option value="watch">{restrictionTypes.watch}</option>
      </Select>
      <TextArea
        label="Reason"
        hint="Only administrators see it. The visitor, reception and the gate do not."
        name="reason"
        rows={3}
        maxLength={300}
        problem={problems.reason}
      />
      <Field
        label="Last day"
        hint="Leave it empty if there is no end."
        name="until"
        type="date"
        problem={problems.ends_at}
      />
      <div>
        <Button type="submit" busy={form.busy}>
          Add restriction
        </Button>
      </div>
    </form>
  );
}

function Lift({ entry, onDone }: { entry: Restriction; onDone: () => Promise<void> }) {
  const { session } = useSession();
  const lift = useAction(async () => {
    await unwrap(
      session.api.POST("/admin/restrictions/{id}/lift", { params: { path: { id: entry.id } } }),
    );
    await onDone();
  });
  return (
    <div className="grid gap-5">
      <Problem error={lift.error} />
      <p>
        {entry.type === "blocked"
          ? "They can book and come in again. Passes that were withdrawn stay withdrawn."
          : "The gate is no longer told to call a supervisor."}
      </p>
      <div>
        <Button busy={lift.busy} onClick={() => void lift.run()}>
          Lift restriction
        </Button>
      </div>
    </div>
  );
}
