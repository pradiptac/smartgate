"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, momentAt, Problem, useAction, useCan } from "@gatepass/web-ui";

import { useSubscription } from "./plan-notice";
import { featureNames, monthName, size, standing, usage } from "./plan-words";

/** What the organization pays for, what it uses of it, and a way to take everything out. */
export function Plan() {
  const can = useCan();
  const subscription = useSubscription();
  return (
    <>
      <h1 className="text-4xl">Plan and data</h1>
      {can("billing.manage") && (
        <div className="mt-6">
          <Problem error={subscription.error} />
          {subscription.isPending && <p className="text-muted">Loading your plan</p>}
          {subscription.data && <Overview plan={subscription.data} />}
        </div>
      )}
      {can("tenant.export") && <Copies />}
    </>
  );
}

function Overview({ plan }: { plan: Schemas["Subscription"] }) {
  const { title, text } = standing(plan);
  const urgent = plan.state === "grace" || plan.state === "ended";
  return (
    <>
      <section className={urgent ? "border-l-4 border-strap bg-card px-5 py-4" : undefined}>
        <h2 className="text-2xl">{title}</h2>
        <p className="mt-2 max-w-prose">{text}</p>
      </section>
      <div className="mt-8 overflow-x-auto" role="group" aria-label="What you use" tabIndex={0}>
        <table className="w-full max-w-3xl border-collapse text-left">
          <thead>
            <tr className="border-b border-line">
              <th className="py-2 pr-4 font-semibold">What you use</th>
              <th className="py-2 pr-4 text-right font-semibold">Now</th>
              <th className="py-2 text-right font-semibold">In your plan</th>
            </tr>
          </thead>
          <tbody>
            {plan.limits.map((limit) => {
              const line = usage(limit);
              return (
                <tr key={limit.key} className="border-b border-line align-top">
                  <th scope="row" className="py-3 pr-4 font-normal">
                    {line.name}
                    {line.share !== undefined && (
                      <span aria-hidden className="mt-2 block h-1.5 max-w-64 bg-line">
                        <span
                          className={`block h-full ${line.note ? "bg-strap" : "bg-green"}`}
                          style={{ width: `${line.share * 100}%` }}
                        />
                      </span>
                    )}
                    {line.note && (
                      <span className="mt-2 block text-sm text-muted">{line.note}</span>
                    )}
                  </th>
                  <td className="py-3 pr-4 text-right whitespace-nowrap tabular-nums">
                    {line.used}
                  </td>
                  <td className="py-3 text-right whitespace-nowrap tabular-nums">
                    {line.included}
                  </td>
                </tr>
              );
            })}
            {plan.features.map(({ key, included }) => (
              <tr key={key} className="border-b border-line">
                <th scope="row" className="py-3 pr-4 font-normal">
                  {featureNames[key]}
                </th>
                <td />
                <td className="py-3 text-right">{included ? "Included" : "Not included"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {plan.months.length > 0 && (
        <section aria-labelledby="months" className="mt-10">
          <h2 id="months" className="text-2xl">
            Visitors who came in
          </h2>
          <dl className="mt-3 grid max-w-xs grid-cols-[1fr_auto] gap-x-6 gap-y-1">
            {plan.months.map(({ month, visitors }) => (
              <div key={month} className="contents">
                <dt>{monthName(month)}</dt>
                <dd className="text-right tabular-nums">{visitors.toLocaleString()}</dd>
              </div>
            ))}
          </dl>
        </section>
      )}
    </>
  );
}

const states: Record<Schemas["DataExport"]["status"], string> = {
  pending: "Being prepared",
  ready: "Ready",
  failed: "Could not be prepared",
  deleted: "Deleted",
};

const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;

/** Copies of all records. Preparing one takes a while, so the page looks again. */
function Copies() {
  const { session } = useSession();
  const queries = useQueryClient();
  const copies = useQuery({
    queryKey: ["data-exports"],
    queryFn: () => unwrap(session.api.GET("/admin/data-exports")),
    refetchInterval: ({ state }) =>
      state.data?.items.some(({ status }) => status === "pending") ? 5_000 : false,
  });
  const prepare = useAction(async () => {
    await unwrap(session.api.POST("/admin/data-exports"));
    await queries.invalidateQueries({ queryKey: ["data-exports"] });
  });
  const fetchCopy = useAction(async (id: string) => {
    const { url } = await unwrap(
      session.api.POST("/admin/data-exports/{id}/link", { params: { path: { id } } }),
    );
    window.location.assign(url);
  });
  const items = copies.data?.items ?? [];
  return (
    <section aria-labelledby="copies" className="mt-14">
      <h2 id="copies" className="text-2xl">
        Copy of all records
      </h2>
      <p className="mt-2 max-w-prose">
        A ZIP file with a table for each kind of record: visits, visitors with their contact
        details, employees, gates, passes and the audit log. Identity documents and photographs are
        not in it. Keep it safe, because it holds personal data.
      </p>
      <p className="mt-2 max-w-prose text-muted">
        You are told when it is ready, and can download it for three days. The other administrators
        are told that you asked for it.
      </p>
      <div className="mt-4 grid gap-4">
        <Problem error={copies.error ?? prepare.error ?? fetchCopy.error} />
        <div>
          <Button
            busy={prepare.busy}
            disabled={items.some(({ status }) => status === "pending")}
            onClick={() => void prepare.run()}
          >
            Prepare a copy
          </Button>
        </div>
        {items.length > 0 && (
          <ul className="max-w-3xl border-t border-line">
            {items.map((copy) => (
              <li
                key={copy.id}
                className="flex min-h-14 flex-wrap items-center justify-between gap-3 border-b border-line py-3"
              >
                <p>
                  <span className="font-semibold">{states[copy.status]}</span>
                  {copy.file_size_bytes !== null && copy.status === "ready" && (
                    <>, {size(copy.file_size_bytes)}</>
                  )}
                  <span className="block text-sm text-muted">
                    {copy.requested_by}, {momentAt(copy.created_at, zone)}
                  </span>
                </p>
                {copy.status === "ready" && (
                  <Button
                    look="quiet"
                    busy={fetchCopy.busy}
                    aria-label={`Download the copy of ${momentAt(copy.created_at, zone)}`}
                    onClick={() => void fetchCopy.run(copy.id)}
                  >
                    Download
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}
