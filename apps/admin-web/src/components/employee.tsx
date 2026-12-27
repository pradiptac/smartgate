"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { LogIn } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState, type ReactNode } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Dialog,
  Problem,
  useAction,
  useCan,
  useMe,
  PageLoading,
  Saved,
  BackLink,
  SectionTitle,
} from "@gatepass/web-ui";

import { EmployeeForm } from "./employee-form";
import { standing } from "./employees";
import { Roles } from "./roles";
import { useUnits } from "./units";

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
      {(person.isPending || units.isPending) && <PageLoading />}
      {person.data && units.data && (
        <div className="grid items-start gap-x-8 gap-y-6 lg:grid-cols-[3fr_2fr]">
          <section aria-label="Details" className="panel grid gap-3">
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
            <Saved>{saved && "Changes saved."}</Saved>
          </section>
          <div className="grid content-start gap-6">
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
    <section aria-labelledby="access" className="panel">
      <SectionTitle id="access" icon={LogIn}>
        Access
      </SectionTitle>
      <p className="mt-2">{standing(person) || "Active, with an account"}</p>
      <div className="mt-3 grid gap-3">
        <Problem error={invite.error ?? (leaving ? null : setStatus.error)} />
        {person.account && can("user.read") && (
          <CompanyAccount userId={person.account.user_id} name={person.full_name} own={own} />
        )}
        <Saved>{sent && "The invitation is on its way. The link in it works for 7 days."}</Saved>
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
            <Button
              look="danger"
              busy={setStatus.busy}
              onClick={() => void setStatus.run("inactive")}
            >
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

/** Says that the person signs in with a company account, and lets them connect another. */
function CompanyAccount({ userId, name, own }: { userId: string; name: string; own: boolean }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const can = useCan();
  const [asking, setAsking] = useState(false);
  const params = { path: { id: userId } };
  const user = useQuery({
    queryKey: ["user", userId],
    queryFn: () => unwrap(session.api.GET("/admin/users/{id}", { params })),
  });
  const forget = useAction(async () => {
    await unwrap(session.api.POST("/admin/users/{id}/company-account/forget", { params }));
    setAsking(false);
    await queries.invalidateQueries({ queryKey: ["user", userId] });
  });
  if (!user.data?.has_company_account) return null;
  return (
    <>
      <p className="text-muted">Signs in with a company account.</p>
      {can("user.manage") && !own && (
        <Button look="quiet" onClick={() => setAsking(true)}>
          Change the company account
        </Button>
      )}
      {asking && (
        <Dialog title={`Another company account for ${name}?`} onClose={() => setAsking(false)}>
          <Problem error={forget.error} />
          <p className="mt-2">
            Do this if IT gave the same person a new account. They are signed out at once. The next
            company account that signs in with their work email is then theirs.
          </p>
          <div className="mt-6 flex flex-wrap gap-3">
            <Button busy={forget.busy} onClick={() => void forget.run()}>
              Allow another account
            </Button>
            <Button look="quiet" onClick={() => setAsking(false)}>
              Cancel
            </Button>
          </div>
        </Dialog>
      )}
    </>
  );
}

export function Page({ title, children }: { title: string; children: ReactNode }) {
  return (
    <>
      <BackLink href="/employees">All employees</BackLink>
      <h1 className="mt-1 mb-8 text-3xl">{title}</h1>
      {children}
    </>
  );
}
