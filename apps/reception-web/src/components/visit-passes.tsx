"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Dialog,
  momentAt,
  PassState,
  passWorks,
  Problem,
  RemarkForm,
  useAction,
  useCan,
  validity,
} from "@gatepass/web-ui";

type Person = Schemas["PersonPass"];
type Step = Person["history"][number];

const steps: Record<Step["action"], string> = {
  issued: "Issued",
  reissued: "Issued again",
  revoked: "Withdrawn",
  expired: "Expired",
  printed: "Printed",
  link_sent: "Sent to the visitor",
};

/** The pass of each person on a visit, and what reception can do with it. */
export function VisitPasses({ id, zone }: { id: string; zone: string }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const can = useCan();
  const [asked, setAsked] = useState<{ person: Person; to: "replace" | "withdraw" }>();
  const passes = useQuery({
    queryKey: ["visits", id, "passes"],
    queryFn: () =>
      unwrap(session.api.GET("/reception/bookings/{id}/passes", { params: { path: { id } } })),
    refetchInterval: 20_000,
  });
  const refresh = () => queries.invalidateQueries({ queryKey: ["visits", id] });
  const issue = async (person: Person, reason: string | null) => {
    await unwrap(
      session.api.POST("/reception/bookings/{id}/passes", {
        params: { path: { id } },
        body: { booking_visitor_id: person.booking_visitor_id, reason },
      }),
    );
    await refresh();
  };
  const first = useAction((person: Person) => issue(person, null));
  const save = useAction(async (person: Person, what: "card" | "pass") => {
    const { id: passId, number } = person.pass!;
    const file = await unwrap(
      session.api.POST("/reception/passes/{id}/print", {
        params: { path: { id: passId } },
        body: { document: what },
        parseAs: "blob",
      }),
    );
    download(file as unknown as Blob, `visitor-${what}-${number}.pdf`);
    await refresh();
  });
  const people = passes.data?.items ?? [];
  if (!passes.error && !people.some((person) => person.pass || person.can_issue)) return null;
  const close = () => setAsked(undefined);
  return (
    <section aria-labelledby="passes" className="mt-12">
      <h2 id="passes" className="text-2xl">
        Passes
      </h2>
      <div className="mt-3">
        <Problem error={passes.error ?? first.error ?? save.error} />
      </div>
      <ul className="mt-3 grid gap-4">
        {people.map((person) => {
          const { pass, full_name: name } = person;
          const unchecked =
            pass?.state === "identity_required" || pass?.state === "identity_rejected";
          const works = pass && passWorks(pass);
          return (
            <li
              key={person.booking_visitor_id}
              className="rounded-lg border border-line bg-card p-5"
            >
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
                <h3 className="text-xl font-semibold">{name}</h3>
                {pass && <PassState pass={pass} />}
              </div>
              {pass ? (
                <p className="mt-1">
                  <span className="font-semibold tabular-nums">{pass.number}</span>
                  <span className="block text-muted">{validity(pass, zone)}</span>
                </p>
              ) : (
                <p className="mt-1 text-muted">No pass yet.</p>
              )}
              {unchecked && (
                <p className="mt-2">
                  You can print the visitor card after the identity document was checked.
                </p>
              )}
              <div className="mt-4 flex flex-wrap gap-3">
                {can("pass.issue") && (works || pass?.state === "used") && (
                  <>
                    {!unchecked && (
                      <Button busy={save.busy} onClick={() => void save.run(person, "card")}>
                        Download card<span className="sr-only"> of {name}</span>
                      </Button>
                    )}
                    <Button
                      look="quiet"
                      busy={save.busy}
                      onClick={() => void save.run(person, "pass")}
                    >
                      Download pass<span className="sr-only"> of {name}</span>
                    </Button>
                  </>
                )}
                {person.can_issue &&
                  (pass ? (
                    <Button look="quiet" onClick={() => setAsked({ person, to: "replace" })}>
                      {works ? "Replace pass" : "Issue new pass"}
                      <span className="sr-only"> of {name}</span>
                    </Button>
                  ) : (
                    <Button busy={first.busy} onClick={() => void first.run(person)}>
                      Issue pass<span className="sr-only"> for {name}</span>
                    </Button>
                  ))}
                {works && can("pass.revoke") && (
                  <Button look="quiet" onClick={() => setAsked({ person, to: "withdraw" })}>
                    Withdraw pass<span className="sr-only"> of {name}</span>
                  </Button>
                )}
              </div>
              {person.history.length > 0 && (
                <details className="mt-4">
                  <summary className="min-h-6 cursor-pointer text-green underline">
                    History of the pass<span className="sr-only"> of {name}</span>
                  </summary>
                  <ol className="mt-3 grid gap-3 border-l-4 border-line pl-4">
                    {person.history.map((step, i) => (
                      <li key={i}>
                        <p>
                          <span className="font-semibold">{steps[step.action]}</span>
                          {step.by && ` by ${step.by}`}
                        </p>
                        {step.reason && <p>{step.reason}</p>}
                        <p className="text-sm text-muted">
                          {step.number}, {momentAt(step.at, zone)}
                        </p>
                      </li>
                    ))}
                  </ol>
                </details>
              )}
            </li>
          );
        })}
      </ul>
      {asked?.to === "replace" && (
        <Dialog title={`New pass for ${asked.person.full_name}?`} onClose={close}>
          <p className="mb-5">
            The earlier code stops working at once. The visitor gets a message with the new one.
          </p>
          <RemarkForm
            label="Reason"
            hint="The visitor does not see it."
            action="Issue new pass"
            required
            send={async (reason) => {
              await issue(asked.person, reason);
              close();
            }}
          />
        </Dialog>
      )}
      {asked?.to === "withdraw" && (
        <Dialog title={`Withdraw the pass of ${asked.person.full_name}?`} onClose={close}>
          <p className="mb-5">
            The code stops working at once, and the visitor gets a message. The visit stays
            approved.
          </p>
          <RemarkForm
            label="Reason"
            hint="The visitor does not see it."
            action="Withdraw pass"
            required
            send={async (reason) => {
              await unwrap(
                session.api.POST("/reception/passes/{id}/revoke", {
                  params: { path: { id: asked.person.pass!.id } },
                  body: { reason: reason ?? "" },
                }),
              );
              await refresh();
              close();
            }}
          />
        </Dialog>
      )}
    </section>
  );
}

function download(file: Blob, name: string) {
  const link = document.createElement("a");
  link.href = URL.createObjectURL(file);
  link.download = name;
  link.click();
  // The browser has begun to read the file by then.
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}
