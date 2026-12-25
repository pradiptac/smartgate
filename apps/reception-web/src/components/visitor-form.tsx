"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Field, Problem, Select, useForm, useMe } from "@gatepass/web-ui";

import { VisitorRow } from "./visitors";

type Details = Schemas["VisitorFields"];

const readDetails = (values: Record<string, string>): Details => ({
  full_name: values.full_name ?? "",
  mobile: values.mobile || null,
  email: values.email || null,
  organization: values.organization || null,
});

/** Name, contacts and organization. The server checks them and says what is wrong. */
export function DetailFields({
  visitor,
  error,
}: {
  visitor?: Schemas["Visitor"];
  error: Error | null;
}) {
  const { session } = useSession();
  const policy = useQuery({
    queryKey: ["visitor-policy"],
    queryFn: () => unwrap(session.api.GET("/reception/visitor-policy")),
  });
  const problems = error instanceof ApiError ? error.fields : {};
  return (
    <>
      <Field
        label="Full name"
        name="full_name"
        autoComplete="off"
        defaultValue={visitor?.full_name}
        problem={problems.full_name}
      />
      <div className="grid gap-5 sm:grid-cols-2">
        <Field
          label="Mobile number"
          name="mobile"
          type="tel"
          autoComplete="off"
          defaultValue={visitor?.mobile?.value}
          problem={problems.mobile}
        />
        <Field
          label="Email"
          name="email"
          type="email"
          autoComplete="off"
          defaultValue={visitor?.email?.value}
          problem={problems.email}
        />
      </div>
      <p className="-mt-3 text-sm text-muted">
        {policy.data?.contact_required
          ? "Enter at least one of the two."
          : "Leave both empty if the visitor has neither."}
      </p>
      <Field
        label="Organization (optional)"
        name="organization"
        autoComplete="off"
        defaultValue={visitor?.organization ?? ""}
        problem={problems.organization}
      />
    </>
  );
}

export function NewVisitor() {
  const { session } = useSession();
  const queries = useQueryClient();
  const router = useRouter();
  const me = useMe();
  const [draft, setDraft] = useState<Details>();
  const locations = useQuery({
    queryKey: ["locations"],
    queryFn: () => unwrap(session.api.GET("/admin/locations")),
  });
  const open = locations.data?.items.filter((l) => l.status === "active") ?? [];
  const form = useForm(async ({ location_id, ...values }) => {
    const body = { ...readDetails(values), location_id: location_id || null };
    const { id } = await unwrap(session.api.POST("/reception/visitors", { body }));
    await queries.invalidateQueries({ queryKey: ["visitors"] });
    router.push(`/visitors/${id}`);
  });
  const read = (event: FormEvent<HTMLFormElement>) => {
    const values = Object.fromEntries(new FormData(event.currentTarget)) as Record<string, string>;
    setDraft(readDetails(values));
  };
  const everywhere = me.data?.roles.some((role) => role.tenant_wide);
  return (
    <>
      <Back />
      <h1 className="mt-1 mb-8 text-4xl">Register a visitor</h1>
      <div className="grid gap-x-12 gap-y-10 lg:grid-cols-[3fr_2fr]">
        <form noValidate onSubmit={form.onSubmit} onInput={read} className="grid gap-5">
          <Problem error={form.error ?? locations.error} />
          <DetailFields error={form.error} />
          {locations.data && (
            <Select
              label="Location"
              name="location_id"
              // The usual case first: the desk where the receptionist sits.
              defaultValue={open.length === 1 ? open[0]!.id : ""}
              problem={form.error instanceof ApiError ? form.error.fields.location_id : undefined}
            >
              <option value="">
                {everywhere ? "No particular location" : "Choose a location"}
              </option>
              {open.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.name}
                </option>
              ))}
            </Select>
          )}
          <div>
            <Button type="submit" busy={form.busy}>
              Register visitor
            </Button>
          </div>
        </form>
        <Matches draft={draft} />
      </div>
    </>
  );
}

/** People who may already be registered. The receptionist decides whether they are the same. */
function Matches({ draft }: { draft?: Details }) {
  const { session } = useSession();
  const wanted = usePause(draft, 400);
  const name = wanted?.full_name.trim() ?? "";
  const matches = useQuery({
    queryKey: ["visitor-matches", wanted],
    enabled: name.length > 2,
    placeholderData: (previous) => previous,
    queryFn: async () => {
      const ask = (body: Details) =>
        unwrap(session.api.POST("/reception/visitors/matches", { body }));
      try {
        return await ask(wanted!);
      } catch (error) {
        // A number or address that is still being typed is not wrong yet. Go by the rest.
        if (!(error instanceof ApiError) || error.status !== 422) throw error;
        const { mobile, email } = error.fields;
        return ask({
          ...wanted!,
          mobile: mobile ? null : wanted!.mobile,
          email: email ? null : wanted!.email,
        });
      }
    },
  });
  const found = name.length > 2 ? (matches.data?.items ?? []) : [];
  const reasons = { mobile: "mobile number", email: "email", full_name: "name" };
  return (
    <section aria-labelledby="matches">
      <h2 id="matches" className="text-xl">
        Been here before?
      </h2>
      <p role="status" className="mt-2 text-muted">
        {found.length > 0
          ? "Compare before you register somebody twice. People can share a name or a phone."
          : "Visitors with the same name, number or email appear here as you type."}
      </p>
      {found.length > 0 && (
        <ul className="mt-4 divide-y divide-line border-y border-line bg-card">
          {found.map(({ visitor, same }) => (
            <VisitorRow
              key={visitor.id}
              visitor={visitor}
              note={`Same ${same.map((field) => reasons[field]).join(" and ")}`}
            />
          ))}
        </ul>
      )}
    </section>
  );
}

/** The value once it has stayed the same for a moment. */
function usePause<T>(value: T, delay: number) {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return settled;
}

/** Changes the details of a registered visitor. */
export function EditDetails({
  visitor,
  onSaved,
}: {
  visitor: Schemas["Visitor"];
  onSaved: () => Promise<void>;
}) {
  const { session } = useSession();
  const form = useForm(async (values) => {
    const params = { path: { id: visitor.id } };
    await unwrap(
      session.api.PUT("/reception/visitors/{id}", { params, body: readDetails(values) }),
    );
    await onSaved();
  });
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      <DetailFields visitor={visitor} error={form.error} />
      <p className="-mt-2 text-sm text-muted">
        A number or email address that you change has to be verified again.
      </p>
      <div>
        <Button type="submit" busy={form.busy}>
          Save changes
        </Button>
      </div>
    </form>
  );
}

export function Back() {
  return (
    <Link href="/visitors" className="inline-flex min-h-11 items-center text-green underline">
      All visitors
    </Link>
  );
}
