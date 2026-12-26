"use client";

import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, momentAt, Problem, useCan } from "../index";

type Item = Schemas["Notification"];

const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;

/** What the signed-in person was told. Whoever opens the page has seen it. */
export function Notifications({ requests }: { requests?: string }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const list = useInfiniteQuery({
    queryKey: ["notifications"],
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/employee/notifications", {
          params: { query: { cursor: pageParam } },
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    refetchInterval: 20_000,
  });
  const items = list.data?.pages.flatMap((page) => page.items) ?? [];
  const newest = items[0]?.created_at;
  const unread = list.data?.pages[0]?.unread ?? 0;
  const { mutate: read } = useMutation({
    mutationFn: (until: string) =>
      unwrap(session.api.POST("/employee/notifications/read", { body: { until } })),
    // The list keeps its marks until somebody comes back to it.
    onSuccess: () => queries.invalidateQueries({ queryKey: ["unread"] }),
  });
  useEffect(() => {
    if (newest && unread > 0) read(newest);
  }, [newest, unread, read]);
  return (
    <>
      <h1 className="text-4xl">Notifications</h1>
      <div className="mt-6">
        <Problem error={list.error} />
      </div>
      <p role="status" className="text-muted">
        {list.isPending && "Loading notifications"}
        {list.isSuccess &&
          items.length === 0 &&
          "Nothing yet. You hear here about requests to visit you, about visitors who have not left, and about emergencies."}
      </p>
      {items.length > 0 && (
        <ul className="mt-2 divide-y divide-line border-y border-line bg-card">
          {items.map((item) => (
            <li key={item.id} className="flex flex-wrap items-start gap-x-6 gap-y-1 px-4 py-3">
              <div className="min-w-0 flex-1 basis-72">
                <p className={`font-semibold ${item.type === "emergency" ? "text-danger" : ""}`}>
                  <Title item={item} requests={requests} />
                </p>
                <p className="break-words">{item.body}</p>
                <p className="text-sm text-muted">{momentAt(item.created_at, zone)}</p>
              </div>
              {!item.read_at && (
                <span className="rounded-md border border-strap bg-strap/15 px-2 py-0.5 text-sm font-semibold">
                  New
                </span>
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

/** Leads to where somebody can act on it, as far as this app has such a page. */
function Title({ item, requests }: { item: Item; requests?: string }) {
  const can = useCan();
  const own = item.type !== "request_for_other" && item.type !== "late";
  const href =
    item.booking_id && can("booking.read")
      ? `/visits/${item.booking_id}`
      : item.booking_id && own
        ? requests
        : undefined;
  if (!href) return item.title;
  return (
    <Link href={href} className="underline underline-offset-4">
      {item.title}
    </Link>
  );
}
