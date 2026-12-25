"use client";

import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

import { Button, Problem, SearchField, Select } from "./controls";
import { visitTime } from "@gatepass/visits";
import { useFilters } from "./use-filters";

type StaffPass = Schemas["StaffPass"];
type IssuedPass = Schemas["IssuedPass"];

const states: Record<StaffPass["state"], string> = {
  ready: "Valid now",
  too_early: "Not valid yet",
  identity_required: "Needs an identity check",
  identity_rejected: "Document rejected",
  used: "Visitor is inside",
  left: "Visitor has left",
  expired: "Expired",
  revoked: "Withdrawn",
  closed: "Visit closed",
};

const causes: Record<NonNullable<StaffPass["revoke_cause"]>, string> = {
  staff: "Withdrawn",
  replaced: "Replaced",
  moved: "Withdrawn, visit moved",
  cancelled: "Withdrawn, visit cancelled",
};

/** Whether a pass can still be used, now or later. */
export const passWorks = ({ state }: StaffPass) =>
  !["used", "left", "expired", "revoked", "closed"].includes(state);

export function PassState({ pass }: { pass: StaffPass }) {
  const look =
    pass.state === "ready" || pass.state === "used"
      ? "border-green bg-green-soft text-green-dark"
      : pass.state === "identity_rejected"
        ? "border-danger bg-danger-soft text-danger"
        : passWorks(pass)
          ? "border-strap bg-strap/20"
          : "border-line bg-concrete text-muted";
  return (
    <span className={`inline-block rounded-md border px-2 py-0.5 text-sm font-semibold ${look}`}>
      {pass.revoke_cause ? causes[pass.revoke_cause] : states[pass.state]}
    </span>
  );
}

/** Every pass at the caller's locations, with a search by number and by name. */
export function IssuedPasses({
  name,
  action,
}: {
  /** How the visitor's name is shown, for example as a link. */
  name?: (pass: IssuedPass) => ReactNode;
  action?: (pass: IssuedPass) => ReactNode;
}) {
  const { session } = useSession();
  const filters = useFilters();
  const search = filters.get("search");
  const status = filters.get("status") as "active" | "consumed" | "expired" | "revoked" | "";
  const list = useInfiniteQuery({
    queryKey: ["passes", { search, status }],
    queryFn: ({ pageParam }) => {
      const query = {
        search: search || undefined,
        status: status || undefined,
        cursor: pageParam,
      };
      return unwrap(session.api.GET("/reception/passes", { params: { query } }));
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
    refetchInterval: 30_000,
  });
  const passes = list.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <>
      <search className="grid items-end gap-4 sm:grid-cols-[2fr_1fr]">
        <SearchField
          label="Number of the pass or name of the visitor"
          value={search}
          onChange={(value) => filters.set("search", value)}
        />
        <Select
          label="Status"
          value={status}
          onChange={(event) => filters.set("status", event.target.value)}
        >
          <option value="">Any</option>
          <option value="active">Not used yet</option>
          <option value="consumed">Used to come in</option>
          <option value="expired">Expired</option>
          <option value="revoked">Withdrawn</option>
        </Select>
      </search>
      <div className="mt-6">
        <Problem error={list.error} />
      </div>
      <p role="status" className="text-muted">
        {list.isLoading && "Loading passes"}
        {list.isSuccess &&
          passes.length === 0 &&
          (search || status
            ? "No pass matches. Try fewer filters."
            : "No passes yet. An approved visit gives each visitor one.")}
      </p>
      {passes.length > 0 && (
        <ul className="mt-2 divide-y divide-line border-y border-line bg-card">
          {passes.map((pass) => (
            <li
              key={pass.id}
              className={`relative flex flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3 ${name ? "hover:bg-green-soft" : ""}`}
            >
              <p className="w-28 shrink-0 tabular-nums">{pass.number}</p>
              <div className="min-w-0 flex-1 basis-56">
                {name?.(pass) ?? <p className="font-semibold">{pass.full_name}</p>}
                <p className="text-sm text-muted">
                  Meets {pass.meeting_person} at {pass.location_name}.{" "}
                  {validity(pass, pass.timezone)}
                </p>
              </div>
              <PassState pass={pass} />
              {action?.(pass)}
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

export const validity = (pass: StaffPass, zone: string) =>
  `Valid ${visitTime(pass.valid_from, pass.valid_until, zone)}`;
