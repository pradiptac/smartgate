"use client";

import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { ScrollText } from "lucide-react";
import { useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Field, Problem, Select, toInstant, useFilters, ListState } from "@gatepass/web-ui";

import { details, sentence, subjects } from "./audit-words";

type Entry = Schemas["AuditEntry"];

const others: Record<Entry["actor_type"], string> = {
  user: "Somebody without an account here",
  visitor: "A visitor",
  system: "GatePass",
  support: "GatePass support",
};
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
const moment = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "medium" });
const nextDay = (day: string) =>
  new Date(Date.parse(`${day}T00:00:00Z`) + 86_400_000).toISOString().slice(0, 10);

/** Who did what, the latest first. Nobody can change or remove an entry. */
export function AuditLog() {
  const { session } = useSession();
  const filters = useFilters();
  const from = filters.get("from");
  const to = filters.get("to");
  const query = {
    resource_type: filters.get("about") || undefined,
    resource_id: filters.get("one") || undefined,
    actor_user_id: filters.get("by") || undefined,
    from: from ? toInstant(from, "00:00", zone) : undefined,
    to: to ? toInstant(nextDay(to), "00:00", zone) : undefined,
  };
  // The name is only for the reader. It comes from the entry that was clicked.
  const [name, setName] = useState("");
  const list = useInfiniteQuery({
    queryKey: ["audit", query],
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/admin/audit-logs", {
          params: { query: { ...query, cursor: pageParam } },
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
  });
  const entries = list.data?.pages.flatMap((page) => page.items) ?? [];
  const narrowed = Object.values(query).some(Boolean);
  return (
    <>
      <h1 className="text-3xl">Audit log</h1>
      <p className="mt-3 max-w-prose text-muted">
        Everything that people and GatePass changed, and who opened identity documents. Entries
        can’t be changed or deleted here.
      </p>
      <search className="mt-8 grid items-end gap-4 sm:grid-cols-3">
        <Select
          label="About"
          value={filters.get("about")}
          onChange={(event) => filters.set("about", event.target.value)}
        >
          <option value="">Anything</option>
          {Object.entries(subjects).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </Select>
        <Field
          label="From"
          type="date"
          value={from}
          onChange={(event) => filters.set("from", event.target.value)}
        />
        <Field
          label="Until"
          type="date"
          value={to}
          onChange={(event) => filters.set("to", event.target.value)}
        />
      </search>
      {(query.actor_user_id || query.resource_id) && (
        <div className="mt-5 flex flex-wrap gap-3">
          {query.actor_user_id && (
            <Button look="quiet" onClick={() => filters.set("by", "")}>
              Only by {name || "one person"}. Show everybody
            </Button>
          )}
          {query.resource_id && (
            <Button look="quiet" onClick={() => filters.set("one", "")}>
              Only about one item. Show all
            </Button>
          )}
        </div>
      )}
      <div className="mt-6">
        <Problem error={list.error} />
      </div>
      <ListState
        icon={ScrollText}
        loading={list.isLoading && "Loading the log"}
        empty={
          list.isSuccess &&
          entries.length === 0 &&
          (narrowed ? "Nothing matches. Try fewer filters." : "Nothing has happened yet.")
        }
      />
      {entries.length > 0 && (
        <ul className="rows mt-2">
          {entries.map((entry) => (
            <li key={entry.id} className="flex flex-wrap gap-x-6 gap-y-1 px-4 py-3">
              <p className="w-44 shrink-0 text-sm text-muted tabular-nums">
                <time dateTime={entry.created_at}>{moment.format(new Date(entry.created_at))}</time>
              </p>
              <div className="min-w-0 flex-1 basis-72">
                <p>
                  <span className="font-semibold">
                    {entry.actor_name ?? others[entry.actor_type]}
                  </span>{" "}
                  {sentence(entry.action)}
                </p>
                <Details
                  entry={entry}
                  onPerson={() => {
                    setName(entry.actor_name ?? "");
                    filters.set("by", entry.actor_user_id ?? "");
                  }}
                  onItem={() => filters.set("one", entry.resource_id ?? "")}
                />
              </div>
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

function Details({
  entry,
  onPerson,
  onItem,
}: {
  entry: Entry;
  onPerson: () => void;
  onItem: () => void;
}) {
  const changes = details(entry.before, entry.after);
  const link = "min-h-9 text-accent underline underline-offset-4";
  return (
    <details>
      <summary className="w-fit cursor-pointer py-1 text-sm text-accent underline underline-offset-4">
        Details
      </summary>
      <div className="grid gap-3 pt-2 pb-1 text-sm">
        {changes.length > 0 && (
          <dl className="grid gap-x-4 gap-y-1 sm:grid-cols-[auto_1fr]">
            {changes.map(({ name, before, after }) => (
              <div key={name} className="contents">
                <dt className="text-muted">{name}</dt>
                <dd className="break-words">
                  {before !== undefined && after !== undefined
                    ? `${before}, then ${after}`
                    : (after ?? `was ${before}`)}
                </dd>
              </div>
            ))}
          </dl>
        )}
        <p className="break-words text-muted">
          {[
            entry.ip_address && `From ${entry.ip_address}`,
            entry.request_id && `request ${entry.request_id}`,
            entry.action,
          ]
            .filter(Boolean)
            .join(", ")}
        </p>
        <p className="flex flex-wrap gap-x-5">
          {entry.actor_user_id && (
            <button type="button" onClick={onPerson} className={link}>
              Only what {entry.actor_name ?? "this person"} did
            </button>
          )}
          {entry.resource_id && (
            <button type="button" onClick={onItem} className={link}>
              Everything about this item
            </button>
          )}
        </p>
      </div>
    </details>
  );
}
