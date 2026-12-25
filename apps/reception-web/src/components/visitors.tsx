"use client";

import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import Link from "next/link";
import type { ReactNode } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  buttonLook,
  Problem,
  restrictionTypes,
  SearchField,
  useCan,
  useFilters,
} from "@gatepass/web-ui";

type Visitor = Schemas["Visitor"];

export function Visitors() {
  const { session } = useSession();
  const can = useCan();
  const filters = useFilters();
  const search = filters.get("search");
  const list = useInfiniteQuery({
    queryKey: ["visitors", search],
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/reception/visitors", {
          params: { query: { search: search || undefined, cursor: pageParam } },
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
  });
  const visitors = list.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-4xl">Visitors</h1>
        {can("visitor.create") && (
          <Link href="/visitors/new" className={buttonLook()}>
            Register visitor
          </Link>
        )}
      </div>
      <search className="mt-8 block max-w-xl">
        <SearchField
          label="Name, organization, or a whole mobile number or email"
          value={search}
          onChange={(value) => filters.set("search", value)}
        />
      </search>
      <div className="mt-6">
        <Problem error={list.error} />
      </div>
      <p role="status" className="text-muted">
        {list.isPending && "Loading visitors"}
        {list.isSuccess &&
          visitors.length === 0 &&
          (search
            ? "Nobody matches. Check the spelling, or enter the whole number or email address."
            : "Nobody is registered yet.")}
      </p>
      {visitors.length > 0 && (
        <ul className="mt-2 divide-y divide-line border-y border-line bg-card">
          {visitors.map((visitor) => (
            <VisitorRow key={visitor.id} visitor={visitor} />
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

/** One visitor, with a link that covers the row so that all of it can be clicked. */
export function VisitorRow({ visitor, note }: { visitor: Visitor; note?: ReactNode }) {
  return (
    <li className="relative flex items-center gap-4 px-4 py-3 hover:bg-green-soft">
      <Portrait visitor={visitor} className="size-12 text-base" />
      <div className="min-w-0 flex-1">
        <Link
          href={`/visitors/${visitor.id}`}
          className="font-semibold underline-offset-4 after:absolute after:inset-0 hover:underline"
        >
          {visitor.full_name}
        </Link>
        <p className="text-sm text-muted">
          {[visitor.organization, visitor.mobile?.value ?? visitor.email?.value]
            .filter(Boolean)
            .join(", ")}
        </p>
        {note && <p className="text-sm">{note}</p>}
        {visitor.restriction && (
          <p
            className={`text-sm font-semibold ${visitor.restriction === "blocked" ? "text-danger" : ""}`}
          >
            {restrictionTypes[visitor.restriction]}
          </p>
        )}
      </div>
      {visitor.location_name && !note && (
        <p className="hidden text-sm text-muted sm:block">{visitor.location_name}</p>
      )}
    </li>
  );
}

/** The photograph, or initials until there is one. The name always stands next to it. */
export function Portrait({
  visitor,
  className,
}: {
  visitor: Pick<Visitor, "full_name" | "photo_url">;
  className: string;
}) {
  if (visitor.photo_url) {
    return (
      // The link is signed and short-lived, so an image optimizer could not use it.
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={visitor.photo_url}
        alt=""
        className={`shrink-0 rounded-lg object-cover ${className}`}
      />
    );
  }
  const words = visitor.full_name.split(" ");
  const initials = [words[0], words.length > 1 ? words.at(-1) : ""].map((w) => w?.[0] ?? "");
  return (
    <span
      aria-hidden
      className={`flex shrink-0 items-center justify-center rounded-lg border border-line bg-concrete font-semibold text-muted ${className}`}
    >
      {initials}
    </span>
  );
}
