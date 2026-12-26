"use client";

import { useQuery } from "@tanstack/react-query";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, cameAt, Problem } from "../index";

import { Face } from "./inside";
import { Alerts } from "./send-alert";

/** As clocks at the locations show it, or with the name of the zone if they differ. */
function clock(at: string, zones: string[]) {
  const same = zones.length > 0 && zones.every((zone) => zone === zones[0]);
  return new Date(at).toLocaleString(undefined, {
    timeZone: same ? zones[0] : undefined,
    timeZoneName: same ? undefined : "short",
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

/** Everybody inside, for an evacuation. It prints, and it always says how old it is. */
export function EmergencyRegister() {
  const { session } = useSession();
  const register = useQuery({
    queryKey: ["register"],
    queryFn: () => unwrap(session.api.GET("/gate/emergency-register")),
    refetchInterval: 15_000,
    // Without a connection it has to fail and say so, and not wait silently.
    networkMode: "always",
  });
  const data = register.data;
  const count = data?.locations.reduce((sum, place) => sum + place.people.length, 0) ?? 0;
  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <h1 className="text-4xl">Emergency register</h1>
        {data && (
          <div className="print:hidden">
            <Button onClick={() => window.print()}>Print</Button>
          </div>
        )}
      </div>
      {register.isPending && <p className="mt-4 text-muted">Loading</p>}
      {!data && (
        <div className="mt-6">
          <Problem error={register.error} />
        </div>
      )}
      {data && (
        <>
          <p className="mt-3 text-lg">
            {count === 1 ? "1 visitor" : `${count} visitors`} inside at{" "}
            <time dateTime={data.generated_at}>
              {clock(
                data.generated_at,
                data.locations.map((place) => place.timezone),
              )}
            </time>
            . Employees are not on this list.
          </p>
          {register.isError && (
            <p
              role="alert"
              className="mt-4 rounded-lg border-l-4 border-danger bg-danger-soft px-4 py-3 font-semibold"
            >
              This list is no longer up to date, because GatePass can&apos;t be reached. People may
              have come or left since the time above.
            </p>
          )}
          <Alerts places={data.locations} />
          {data.locations.map((place) => (
            <section key={place.id} aria-labelledby={place.id} className="mt-10 print:mt-6">
              <h2 id={place.id} className="text-2xl">
                {place.name}
              </h2>
              {place.people.length === 0 ? (
                <p className="mt-2 text-muted">No visitor is inside.</p>
              ) : (
                <div
                  className="mt-3 overflow-x-auto"
                  tabIndex={0}
                  role="group"
                  aria-label={place.name}
                >
                  <table className="w-full border-y border-line bg-card text-left">
                    <thead>
                      <tr className="border-b border-line text-sm text-muted">
                        <th className="py-2 pl-4 font-normal">Visitor</th>
                        <th className="px-4 py-2 font-normal">Person to meet</th>
                        <th className="px-4 py-2 font-normal">Came in</th>
                        <th className="px-4 py-2 font-normal">Purpose</th>
                        <th className="hidden px-4 py-2 font-normal print:table-cell">Safe</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-line">
                      {place.people.map((person) => (
                        <tr key={person.visit_id} className="break-inside-avoid align-top">
                          <td className="flex min-w-56 gap-4 py-3 pl-4">
                            <Face person={person} className="size-14 text-base" />
                            <div>
                              <p className="font-semibold">{person.full_name}</p>
                              <p className="text-sm text-muted">{person.organization}</p>
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            {person.meeting_person}
                            <p className="text-sm text-muted">{person.department}</p>
                          </td>
                          <td className="px-4 py-3 tabular-nums">
                            {cameAt(person)}
                            <p className="text-sm text-muted">{person.gate_name}</p>
                            {person.overdue && (
                              <p className="text-sm font-semibold">Should have left</p>
                            )}
                          </td>
                          <td className="px-4 py-3">{person.purpose}</td>
                          <td className="hidden px-4 py-3 print:table-cell">
                            <span className="block size-6 border border-ink" />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          ))}
        </>
      )}
    </>
  );
}
