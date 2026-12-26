"use client";

import { keepPreviousData, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useCallback, useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Field,
  PersonPicker,
  Problem,
  Select,
  todayAt,
  useAction,
  useCan,
  useFilters,
  type Person,
} from "../index";

import { download } from "./download";

type Info = Schemas["ReportInfo"];
type Column = Schemas["Report"]["columns"][number];

const formats = { xlsx: "Excel", csv: "CSV", pdf: "PDF" } as const;
type Format = keyof typeof formats;

const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
// A moment is what the clocks at the location show, so nothing may be converted.
const clock = new Intl.DateTimeFormat(undefined, {
  timeZone: "UTC",
  dateStyle: "medium",
  timeStyle: "short",
});

const shown = (column: Column, cell: string) =>
  column.kind === "moment" && cell ? clock.format(new Date(`${cell}Z`)) : cell;

/** Tables about a period, to read and to take out. */
export function Reports() {
  const { session } = useSession();
  const reports = useQuery({
    queryKey: ["reports"],
    queryFn: () => unwrap(session.api.GET("/admin/reports")),
  });
  const filters = useFilters();
  const items = reports.data?.items ?? [];
  const info = items.find(({ key }) => key === filters.get("report")) ?? items[0];
  return (
    <>
      <h1 className="text-4xl">Reports</h1>
      <div className="mt-6">
        <Problem error={reports.error} />
        {reports.isPending && <p className="text-muted">Loading reports</p>}
      </div>
      {info && (
        <>
          <search className="grid items-end gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <Select
              label="Report"
              value={info.key}
              onChange={(event) => filters.set("report", event.target.value)}
            >
              {items.map(({ key, title }) => (
                <option key={key} value={key}>
                  {title}
                </option>
              ))}
            </Select>
            <Units info={info} />
          </search>
          <p className="mt-4 max-w-prose text-muted">{info.description}</p>
          {info.filters.includes("visitor_id") && filters.get("visitor_id") && (
            <p className="mt-3 flex flex-wrap items-center gap-3 font-semibold">
              Only one visitor.
              <Button look="quiet" onClick={() => filters.set("visitor_id", "")}>
                Show everybody
              </Button>
            </p>
          )}
          <Table info={info} />
        </>
      )}
    </>
  );
}

/** What the report in view is about, as the API wants it. */
function useQuestion(info: Info) {
  const filters = useFilters();
  const today = todayAt(zone);
  const query: Record<string, string> = {};
  if (info.dated) {
    query.from = filters.get("from") || today;
    query.to = filters.get("to") || today;
  }
  for (const name of info.filters) {
    if (filters.get(name)) query[name] = filters.get(name);
  }
  return query;
}

/** The filters that the report has, as far as there is something to choose from. */
function Units({ info }: { info: Info }) {
  const { session } = useSession();
  const can = useCan();
  const filters = useFilters();
  const { from, to } = useQuestion(info);
  const mayList = can("organization.read");
  const locations = useQuery({
    queryKey: ["locations"],
    queryFn: () => unwrap(session.api.GET("/admin/locations")),
    enabled: mayList,
  });
  const departments = useQuery({
    queryKey: ["departments"],
    queryFn: () => unwrap(session.api.GET("/admin/departments")),
    enabled: mayList,
  });
  const gates = useQuery({
    queryKey: ["gates"],
    queryFn: () => unwrap(session.api.GET("/admin/gates")),
    enabled: mayList,
  });
  const [picked, setPicked] = useState<Person>();
  const employee = filters.get("employee_id");
  // The address holds the choice after a reload, but not the name.
  const person =
    picked?.id === employee ? picked : { id: employee, full_name: "The person chosen before" };
  const search = useCallback(
    async (text: string) => {
      const { items, next_cursor } = await unwrap(
        session.api.GET("/admin/employees", { params: { query: { search: text } } }),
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
  const lists = [
    { name: "location_id", label: "Location", items: locations.data?.items },
    { name: "department_id", label: "Department", items: departments.data?.items },
    { name: "gate_id", label: "Gate", items: gates.data?.items },
  ] as const;
  return (
    <>
      {info.dated && (
        <>
          <Field
            label="From"
            type="date"
            value={from}
            onChange={(event) => filters.set("from", event.target.value)}
          />
          <Field
            label="To"
            type="date"
            value={to}
            onChange={(event) => filters.set("to", event.target.value)}
          />
        </>
      )}
      {lists.map(
        ({ name, label, items = [] }) =>
          info.filters.includes(name) &&
          items.length > 1 && (
            <Select
              key={name}
              label={label}
              value={filters.get(name)}
              onChange={(event) => filters.set(name, event.target.value)}
            >
              <option value="">All</option>
              {items.map((unit) => (
                <option key={unit.id} value={unit.id}>
                  {unit.name}
                </option>
              ))}
            </Select>
          ),
      )}
      {info.filters.includes("employee_id") && can("employee.read") && (
        <PersonPicker
          label="Person to meet"
          value={employee ? person : undefined}
          onChange={(next) => {
            setPicked(next);
            filters.set("employee_id", next?.id ?? "");
          }}
          search={search}
        />
      )}
    </>
  );
}

function Table({ info }: { info: Info }) {
  const { session } = useSession();
  const can = useCan();
  const query = useQuestion(info);
  const path = { report: info.key };
  const list = useInfiniteQuery({
    queryKey: ["report", info.key, query],
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/admin/reports/{report}", {
          params: { path, query: { ...query, offset: pageParam } },
        }),
      ),
    initialPageParam: 0,
    getNextPageParam: (page, pages) => {
      const seen = pages.reduce((sum, { rows }) => sum + rows.length, 0);
      return page.rows.length > 0 && seen < page.total ? seen : undefined;
    },
    placeholderData: (last, before) =>
      before?.queryKey[1] === info.key ? keepPreviousData(last) : undefined,
  });
  const [saving, setSaving] = useState<Format>();
  const save = useAction(async (format: Format) => {
    setSaving(format);
    const file = await unwrap(
      session.api.POST("/admin/reports/{report}/export", {
        params: { path, query },
        body: { format },
        parseAs: "blob",
      }),
    );
    const days = info.dated ? `${query.from}-to-${query.to}` : todayAt(zone);
    download(file as unknown as Blob, `${info.key}-${days}.${format}`);
  });
  const report = list.data?.pages[0];
  const rows = list.data?.pages.flatMap((page) => page.rows) ?? [];
  const total = report?.total ?? 0;
  const problem = list.error ?? save.error;
  const wrong = problem instanceof ApiError ? Object.values(problem.fields) : [];
  return (
    <>
      <div className="mt-6">
        <Problem error={problem} />
        {wrong.map((text) => (
          <p key={text} className="mt-2 text-danger">
            {text}
          </p>
        ))}
      </div>
      <div className="mt-4 flex flex-wrap items-center justify-between gap-4">
        <p role="status" className="text-muted">
          {list.isLoading && "Loading the report"}
          {list.isSuccess &&
            (total === 0
              ? `Nothing to report${info.dated ? " in this period" : ""}.`
              : total === 1
                ? "1 row"
                : `${total} rows`)}
        </p>
        {can("report.export") && total > 0 && !list.error && (
          <div className="flex flex-wrap gap-3">
            {(Object.keys(formats) as Format[]).map((format) => (
              <Button
                key={format}
                look="quiet"
                busy={save.busy && saving === format}
                onClick={() => void save.run(format)}
              >
                Download {formats[format]}
              </Button>
            ))}
          </div>
        )}
      </div>
      {report && rows.length > 0 && !list.error && (
        <div
          className="mt-3 overflow-x-auto border-y border-line bg-card"
          tabIndex={0}
          role="group"
          aria-label={report.title}
        >
          <table className="w-full text-left text-sm">
            <thead>
              <tr className="border-b border-line text-muted">
                {report.columns.map((column) => (
                  <th
                    key={column.key}
                    scope="col"
                    className={`px-3 py-2 font-normal whitespace-nowrap ${column.kind === "number" ? "text-right" : ""}`}
                  >
                    {column.label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {rows.map((row, at) => (
                <tr key={at} className="align-top">
                  {report.columns.map((column, i) => (
                    <td
                      key={column.key}
                      className={`px-3 py-2 ${
                        column.kind === "text"
                          ? "min-w-36"
                          : `whitespace-nowrap tabular-nums ${column.kind === "number" ? "text-right" : ""}`
                      } ${i === 0 ? "font-semibold" : ""}`}
                    >
                      {shown(column, row[i] ?? "")}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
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
