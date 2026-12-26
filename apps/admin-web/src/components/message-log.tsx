"use client";

import { keepPreviousData, useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, buttonLook, Problem, Select, useAction, useFilters } from "@gatepass/web-ui";

import { nameOf, outcome, stateNames } from "./message-words";

type State = Schemas["MessageState"];

const moment = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });
const look: Record<State, string> = {
  failed: "border-danger bg-danger-soft text-danger",
  retrying: "border-strap bg-strap/15",
  planned: "border-line bg-concrete text-muted",
  sent: "border-green bg-green-soft text-green",
  dropped: "border-line bg-concrete text-muted",
};

/** What became of messages. It says neither to whom they went nor what they said. */
export function MessageLog() {
  const { session } = useSession();
  const queries = useQueryClient();
  const filters = useFilters();
  const state = filters.get("state") as State | "";
  const [again, setAgain] = useState<string>();
  const list = useInfiniteQuery({
    queryKey: ["messages", state],
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/admin/messages", {
          params: { query: { state: state || undefined, cursor: pageParam } },
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
  });
  const retry = useAction(async (messageID: string) => {
    setAgain(messageID);
    await unwrap(
      session.api.POST("/admin/messages/{messageID}/retry", { params: { path: { messageID } } }),
    );
    await queries.invalidateQueries({ queryKey: ["messages"] });
  });
  const messages = list.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <h1 className="text-4xl">Messages</h1>
        <Link href="/messages/wording" className={buttonLook("quiet")}>
          Change what they say
        </Link>
      </div>
      <p className="mt-3 max-w-prose text-muted">
        Email, text messages and alerts on phones that GatePass sent or tried to send. What they
        said and who got them is not kept here.
      </p>
      <search className="mt-8 block max-w-xs">
        <Select
          label="Outcome"
          value={state}
          onChange={(event) => filters.set("state", event.target.value)}
        >
          <option value="">Any</option>
          {Object.entries(stateNames).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </Select>
      </search>
      <div className="mt-6">
        <Problem error={list.error ?? retry.error} />
      </div>
      <p role="status" className="text-muted">
        {list.isLoading && "Loading messages"}
        {list.isSuccess &&
          messages.length === 0 &&
          (state ? "There is no such message." : "Nothing has been sent yet.")}
      </p>
      {messages.length > 0 && (
        <ul className="mt-2 divide-y divide-line border-y border-line bg-card">
          {messages.map((message) => (
            <li key={message.id} className="flex flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3">
              <p className="w-40 shrink-0 text-sm text-muted tabular-nums">
                {moment.format(new Date(message.created_at))}
              </p>
              <div className="min-w-0 flex-1 basis-64">
                <p className="font-semibold">{nameOf(message)}</p>
                <p className="text-sm text-muted">
                  {[
                    outcome(message),
                    message.next_at && `Next at ${moment.format(new Date(message.next_at))}`,
                  ]
                    .filter(Boolean)
                    .join(". ")}
                </p>
              </div>
              <span
                className={`rounded-md border px-2 py-0.5 text-sm font-semibold ${look[message.state]}`}
              >
                {stateNames[message.state]}
              </span>
              {message.can_retry && (
                <Button
                  look="quiet"
                  aria-label={`Try again: ${nameOf(message)}`}
                  busy={retry.busy && again === message.id}
                  onClick={() => void retry.run(message.id)}
                >
                  Try again
                </Button>
              )}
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
