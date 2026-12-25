"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type ReactNode } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Dialog, Problem, useAction, useMe } from "@gatepass/web-ui";

import { EmployeeForm } from "./employee-form";
import { standing } from "./employees";
import { Roles } from "./roles";
import { useCan, useUnits } from "./units";

export function NewEmployee() {
  const { session } = useSession();
  const queries = useQueryClient();
  const router = useRouter();
  const units = useUnits();
  return (
    <Page title="Add an employee">
      <Problem error={units.error} />
      {units.data && (
        <EmployeeForm
          units={units.data}
          onSave={async (details, invite) => {
            const body = { ...details, invite };
            const { id } = await unwrap(session.api.POST("/admin/employees", { body }));
            await queries.invalidateQueries({ queryKey: ["employees"] });
            router.push(`/employees/${id}`);
          }}
        />
      )}
    </Page>
  );
}

export function Employee({ id }: { id: string }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const units = useUnits();
  const can = useCan();
  const [saved, setSaved] = useState(false);
  const params = { path: { id } };
  const person = useQuery({
    queryKey: ["employee", id],
    queryFn: () => unwrap(session.api.GET("/admin/employees/{id}", { params })),
  });
  const refresh = async () => {
    await Promise.all([
      queries.invalidateQueries({ queryKey: ["employee", id] }),
      queries.invalidateQueries({ queryKey: ["employees"] }),
    ]);
  };
  return (
    <Page title={person.data?.full_name ?? "Employee"}>
      <Problem error={person.error ?? units.error} />
      {(person.isPending || units.isPending) && <p className="text-muted">Loading</p>}
      {person.data && units.data && (
        <div className="grid gap-x-12 gap-y-10 lg:grid-cols-[3fr_2fr]">
          <section aria-label="Details">
            <EmployeeForm
              units={units.data}
              person={person.data}
              readOnly={!can("employee.update")}
              onSave={async (body) => {
                setSaved(false);
                await unwrap(session.api.PUT("/admin/employees/{id}", { params, body }));
                await refresh();
                setSaved(true);
              }}
            />
            <p role="status" className="mt-3 text-green">
              {saved && "Changes saved."}
            </p>
          </section>
          <div className="grid content-start gap-10">
            <Access person={person.data} onChange={refresh} />
            {person.data.account && can("role.manage") && (
              <Roles userId={person.data.account.user_id} units={units.data} />
            )}
          </div>
        </div>
      )}
    </Page>
  );
}

type Status = Schemas["EmployeeStatus"];

/** Whether the person can use GatePass. */
function Access({
  person,
  onChange,
}: {
  person: Schemas["Employee"];
  onChange: () => Promise<void>;
}) {
  const { session } = useSession();
  const me = useMe();
  const can = useCan();
  const [leaving, setLeaving] = useState(false);
  const [sent, setSent] = useState(false);
  const params = { path: { id: person.id } };
  const setStatus = useAction(async (status: Status) => {
    await unwrap(session.api.PUT("/admin/employees/{id}/status", { params, body: { status } }));
    setLeaving(false);
    setSent(false);
    await onChange();
  });
  const invite = useAction(async () => {
    setSent(false);
    await unwrap(session.api.POST("/admin/employees/{id}/invite", { params }));
    setSent(true);
    await onChange();
  });
  const own = me.data?.employee_id === person.id;
  const active = person.status === "active";
  const waiting = !person.account || person.account.status === "invited";
  return (
    <section aria-labelledby="access">
      <h2 id="access" className="text-xl">
        Access
      </h2>
      <p className="mt-2">{standing(person) || "Active, with an account"}</p>
      <div className="mt-3 grid gap-3">
        <Problem error={invite.error ?? (leaving ? null : setStatus.error)} />
        <p role="status" className="text-green">
          {sent && "The invitation is on its way. The link in it works for 7 days."}
        </p>
        {can("employee.create") && active && waiting && (
          <Button look="quiet" busy={invite.busy} onClick={() => void invite.run()}>
            {person.account ? "Send a new invitation" : "Send an invitation"}
          </Button>
        )}
        {can("employee.suspend") && !own && (
          <>
            {!active && (
              <Button
                look="quiet"
                busy={setStatus.busy}
                onClick={() => void setStatus.run("active")}
              >
                Activate
              </Button>
            )}
            {active && (
              <Button
                look="quiet"
                busy={setStatus.busy}
                onClick={() => void setStatus.run("suspended")}
              >
                Suspend for now
              </Button>
            )}
            {person.status !== "inactive" && (
              <Button look="quiet" onClick={() => setLeaving(true)}>
                Deactivate
              </Button>
            )}
          </>
        )}
      </div>
      {leaving && (
        <Dialog title={`Deactivate ${person.full_name}?`} onClose={() => setLeaving(false)}>
          <Problem error={setStatus.error} />
          <p className="mt-2">
            They are signed out at once. They can no longer sign in, be chosen by visitors or
            approve a visit. You can activate them again later.
          </p>
          <div className="mt-6 flex flex-wrap gap-3">
            <Button busy={setStatus.busy} onClick={() => void setStatus.run("inactive")}>
              Deactivate
            </Button>
            <Button look="quiet" onClick={() => setLeaving(false)}>
              Cancel
            </Button>
          </div>
        </Dialog>
      )}
    </section>
  );
}

export function Page({ title, children }: { title: string; children: ReactNode }) {
  return (
    <>
      <Link href="/employees" className="inline-flex min-h-11 items-center text-green underline">
        All employees
      </Link>
      <h1 className="mt-1 mb-8 text-4xl">{title}</h1>
      {children}
    </>
  );
}
