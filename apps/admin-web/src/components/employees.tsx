"use client";

import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { Users } from "lucide-react";
import Link from "next/link";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  buttonLook,
  Problem,
  SearchField,
  Select,
  useCan,
  useFilters,
  ListState,
  Portrait,
  Badge,
} from "@gatepass/web-ui";

import { useUnits } from "./units";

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
        <h1 className="text-3xl">Employees</h1>
        {can("employee.create") && (
          <div className="flex flex-wrap gap-3">
            <Link href="/employees/import" className={buttonLook("quiet")}>
              Import from a file
            </Link>
            <Link href="/employees/new" className={buttonLook()}>
              Add employee
            </Link>
          </div>
        )}
      </div>
      <search className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-[2fr_1fr_1fr_1fr]">
        <SearchField
          label="Name, email, mobile or code"
          value={filters.get("search")}
          onChange={(value) => filters.set("search", value)}
        />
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
      <ListState
        icon={Users}
        loading={list.isPending && "Loading employees"}
        empty={
          list.isSuccess &&
          people.length === 0 &&
          (filtered ? "Nobody matches. Try fewer filters." : "Nobody yet. Add your first employee.")
        }
      />
      {people.length > 0 && (
        <ul className="rows mt-2">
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
    <li className="relative grid gap-x-6 gap-y-1 px-4 py-3 hover:bg-accent-soft/60 sm:grid-cols-[3fr_3fr_2fr] sm:items-center">
      <div className="flex items-center gap-4">
        <Portrait visitor={person} round className="size-10 text-sm" />
        <div className="min-w-0">
          <Link
            href={`/employees/${person.id}`}
            // The link covers the row, so that all of it can be clicked.
            className="font-semibold underline-offset-4 after:absolute after:inset-0 hover:underline"
          >
            {person.full_name}
          </Link>
          <p className="text-sm text-muted">{place.filter(Boolean).join(", ")}</p>
        </div>
      </div>
      <p className="text-sm break-words text-muted max-sm:pl-14">
        {person.work_email ?? person.work_mobile}
      </p>
      {standing(person) && (
        <div className="max-sm:pl-14 sm:justify-self-end">
          <Badge tone={person.status === "active" ? "wait" : "off"}>{standing(person)}</Badge>
        </div>
      )}
    </li>
  );
}
