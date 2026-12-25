"use client";

import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Field, Problem, Select } from "@gatepass/web-ui";

import { useCan, useUnits } from "./units";

const linkButton =
  "inline-flex min-h-11 items-center rounded-lg px-5 font-semibold bg-green text-card hover:bg-green-dark";
const quietLink =
  "inline-flex min-h-11 items-center rounded-lg border border-line bg-card px-5 font-semibold hover:border-ink";

/** The filters are in the address, so going back from a person returns to the same list. */
function useFilters() {
  const params = useSearchParams();
  const set = (name: string, value: string) => {
    const next = new URLSearchParams(window.location.search);
    if (value) next.set(name, value);
    else next.delete(name);
    window.history.replaceState(null, "", `?${next}`);
  };
  return { get: (name: string) => params.get(name) ?? "", set };
}

export function Employees() {
  const { session } = useSession();
  const units = useUnits();
  const can = useCan();
  const filters = useFilters();
  const query = {
    search: filters.get("search") || undefined,
    status: (filters.get("status") as Schemas["EmployeeStatus"]) || undefined,
    department_id: filters.get("department") || undefined,
    location_id: filters.get("location") || undefined,
  };
  const list = useInfiniteQuery({
    queryKey: ["employees", query],
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/admin/employees", { params: { query: { ...query, cursor: pageParam } } }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
  });
  const people = list.data?.pages.flatMap((page) => page.items) ?? [];
  const filtered = Object.values(query).some(Boolean);
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-4xl">Employees</h1>
        {can("employee.create") && (
          <div className="flex flex-wrap gap-3">
            <Link href="/employees/import" className={quietLink}>
              Import from a file
            </Link>
            <Link href="/employees/new" className={linkButton}>
              Add employee
            </Link>
          </div>
        )}
      </div>
      <search className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-[2fr_1fr_1fr_1fr]">
        <Search value={filters.get("search")} onChange={(value) => filters.set("search", value)} />
        <Select
          label="Location"
          value={filters.get("location")}
          onChange={(event) => filters.set("location", event.target.value)}
        >
          <option value="">Any</option>
          {units.data?.locations.map((l) => (
            <option key={l.id} value={l.id}>
              {l.name}
            </option>
          ))}
        </Select>
        <Select
          label="Department"
          value={filters.get("department")}
          onChange={(event) => filters.set("department", event.target.value)}
        >
          <option value="">Any</option>
          {units.data?.departments.map((d) => (
            <option key={d.id} value={d.id}>
              {d.name}
            </option>
          ))}
        </Select>
        <Select
          label="Status"
          value={filters.get("status")}
          onChange={(event) => filters.set("status", event.target.value)}
        >
          <option value="">Any</option>
          <option value="active">Active</option>
          <option value="suspended">Suspended</option>
          <option value="inactive">Inactive</option>
        </Select>
      </search>
      <div className="mt-6">
        <Problem error={list.error} />
      </div>
      <p role="status" className="text-muted">
        {list.isPending && "Loading employees"}
        {list.isSuccess &&
          people.length === 0 &&
          (filtered
            ? "Nobody matches. Try fewer filters."
            : "Nobody yet. Add your first employee.")}
      </p>
      {people.length > 0 && (
        <ul className="mt-2 divide-y divide-line border-y border-line bg-card">
          {people.map((person) => (
            <Person key={person.id} person={person} />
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

function Search({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const [text, setText] = useState(value);
  useEffect(() => {
    if (text.trim() === value) return;
    const timer = setTimeout(() => onChange(text.trim()), 250);
    return () => clearTimeout(timer);
  }, [text, value, onChange]);
  return (
    <Field
      label="Name, email, mobile or code"
      type="search"
      value={text}
      onChange={(event) => setText(event.target.value)}
    />
  );
}

/** What stands out about somebody, or nothing when all is as usual. */
export function standing(person: Schemas["Employee"]) {
  if (person.status === "inactive") return "Inactive";
  if (person.status === "suspended") return "Suspended";
  if (!person.account) return "Not invited";
  if (person.account.status === "invited") return "Invited, has not joined yet";
  if (person.account.status === "suspended") return "Account suspended";
  return "";
}

function Person({ person }: { person: Schemas["Employee"] }) {
  const place = [person.designation, person.department_name ?? person.company_name];
  return (
    <li className="relative grid gap-x-6 px-4 py-3 hover:bg-green-soft sm:grid-cols-[3fr_3fr_2fr] sm:items-center">
      <div>
        <Link
          href={`/employees/${person.id}`}
          // The link covers the row, so that all of it can be clicked.
          className="font-semibold underline-offset-4 after:absolute after:inset-0 hover:underline"
        >
          {person.full_name}
        </Link>
        <p className="text-sm text-muted">{place.filter(Boolean).join(", ")}</p>
      </div>
      <p className="text-sm break-words text-muted">{person.work_email ?? person.work_mobile}</p>
      <p className="text-sm">{standing(person)}</p>
    </li>
  );
}
