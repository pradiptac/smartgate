"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { BadgeCheck, Ban, Trash2 } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  buttonLook,
  CodeField,
  Dialog,
  Problem,
  Restrictions,
  useAction,
  useCan,
  useForm,
  useMe,
  PageLoading,
  Note,
  Portrait,
  SectionTitle,
} from "../index";

import { day } from "./labels";
import { Documents } from "./documents";
import { TakePhoto } from "./photo";
import { Back, EditDetails } from "./visitor-form";

import { VisitsOf } from "./visits";

type Window = "details" | "photo" | "delete" | Schemas["ContactType"];

const dayAgo = (days: number) =>
  new Date(Date.now() - days * 86_400_000).toISOString().slice(0, 10);

/** Everything reception knows about one visitor. */
export function Visitor({ id }: { id: string }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const can = useCan();
  const [open, setOpen] = useState<Window>();
  const query = useQuery({
    queryKey: ["visitor", id],
    queryFn: () =>
      unwrap(session.api.GET("/reception/visitors/{id}", { params: { path: { id } } })),
  });
  const done = async () => {
    await Promise.all([
      queries.invalidateQueries({ queryKey: ["visitor", id] }),
      queries.invalidateQueries({ queryKey: ["visitors"] }),
    ]);
    setOpen(undefined);
  };
  const close = () => setOpen(undefined);
  const visitor = query.data;
  const mayChange = can("visitor.update");
  return (
    <>
      <Back />
      <Problem error={query.error} />
      {query.isPending && <PageLoading />}
      {visitor && (
        <>
          <div className="panel mt-2 flex flex-wrap items-start gap-x-8 gap-y-6">
            <div className="grid gap-3">
              <Portrait visitor={visitor} className="size-40 text-4xl" />
              {mayChange && (
                <Button look="quiet" onClick={() => setOpen("photo")}>
                  {visitor.photo_url ? "Replace photo" : "Add photo"}
                </Button>
              )}
            </div>
            <div className="min-w-0 flex-1 basis-72">
              <h1 className="text-3xl break-words">{visitor.full_name}</h1>
              {visitor.organization && <p className="mt-2 text-lg">{visitor.organization}</p>}
              <p className="mt-1 text-muted">
                Registered on {day(visitor.created_at)}
                {visitor.location_name && ` at ${visitor.location_name}`}
              </p>
              {visitor.restriction && (
                <Note
                  tone={visitor.restriction === "blocked" ? "bad" : "wait"}
                  className="mt-4 max-w-xl"
                >
                  {visitor.restriction === "blocked"
                    ? "This person is on the restriction list. They can't book or come in. An administrator can say why."
                    : "Call a supervisor before you let this person in. An administrator can say why."}
                </Note>
              )}
              <dl className="mt-6 grid max-w-xl gap-x-6 gap-y-2 sm:grid-cols-[auto_1fr]">
                {(["mobile", "email"] as const).map((type) => (
                  <Contact
                    key={type}
                    type={type}
                    contact={visitor[type]}
                    onVerify={mayChange ? () => setOpen(type) : undefined}
                  />
                ))}
              </dl>
              <div className="mt-6 flex flex-wrap gap-3">
                {can("booking.create") &&
                  can("visitor.create") &&
                  visitor.restriction !== "blocked" && (
                    <Link href={`/visitors/${id}/visit`} className={buttonLook()}>
                      Start a visit
                    </Link>
                  )}
                {mayChange && (
                  <Button look="quiet" onClick={() => setOpen("details")}>
                    Edit details
                  </Button>
                )}
                {can("report.read") && (
                  <Link
                    href={`/reports?report=visits&visitor_id=${id}&from=${dayAgo(91)}`}
                    className={buttonLook("quiet")}
                  >
                    Last three months
                  </Link>
                )}
              </div>
            </div>
          </div>
          {can("booking.read") && <VisitsOf visitorId={id} />}
          {can("visitor.document.read") && <Documents visitor={visitor} />}
          {can("visitor.restrict") && (
            <section aria-labelledby="restrictions" className="mt-10">
              <SectionTitle id="restrictions" icon={Ban}>
                Restrictions
              </SectionTitle>
              <Restrictions visitor={visitor} />
            </section>
          )}
          {can("visitor.delete") && (
            <section aria-labelledby="delete" className="mt-14 max-w-xl">
              <SectionTitle id="delete" icon={Trash2}>
                Delete the details
              </SectionTitle>
              <p className="mt-3 text-muted">
                For somebody who asks you to. Otherwise it happens by itself, some time after the
                last visit.
              </p>
              <Button look="quiet" className="mt-4" onClick={() => setOpen("delete")}>
                Delete details
              </Button>
            </section>
          )}
          {open === "details" && (
            <Dialog title="Edit details" onClose={close}>
              <EditDetails visitor={visitor} onSaved={done} />
            </Dialog>
          )}
          {open === "delete" && (
            <Dialog title={`Delete the details of ${visitor.full_name}?`} onClose={close}>
              <DeleteDetails visitorId={id} onCancel={close} />
            </Dialog>
          )}
          {open === "photo" && (
            <Dialog title={`Photo of ${visitor.full_name}`} onClose={close}>
              <TakePhoto visitorId={id} onSaved={done} />
            </Dialog>
          )}
          {(open === "mobile" || open === "email") && (
            <Dialog title={`Verify the ${names[open].toLowerCase()}`} onClose={close}>
              <VerifyContact
                visitorId={id}
                type={open}
                value={visitor[open]!.value}
                onVerified={done}
              />
            </Dialog>
          )}
        </>
      )}
    </>
  );
}

const names = { mobile: "Mobile number", email: "Email address" };

function Contact({
  type,
  contact,
  onVerify,
}: {
  type: Schemas["ContactType"];
  contact: Schemas["VisitorContact"];
  onVerify?: () => void;
}) {
  return (
    <>
      <dt className="text-muted sm:py-2.5">{names[type]}</dt>
      <dd className="flex flex-wrap items-center gap-x-4 sm:min-h-11">
        {contact ? (
          <>
            <span className="break-all">{contact.value}</span>
            {contact.verified_at ? (
              <span className="flex items-center gap-1.5 text-green">
                <BadgeCheck aria-hidden className="size-4.5" />
                Verified on {day(contact.verified_at)}
              </span>
            ) : (
              <span className="text-muted">
                Not verified
                {onVerify && (
                  <button
                    type="button"
                    onClick={onVerify}
                    className="ml-3 min-h-11 font-semibold text-accent underline"
                  >
                    Verify<span className="sr-only"> {names[type].toLowerCase()}</span>
                  </button>
                )}
              </span>
            )}
          </>
        ) : (
          <span className="text-muted">None</span>
        )}
      </dd>
    </>
  );
}

function DeleteDetails({ visitorId, onCancel }: { visitorId: string; onCancel: () => void }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const router = useRouter();
  const action = useAction(async () => {
    const params = { path: { id: visitorId } };
    await unwrap(session.api.DELETE("/admin/visitors/{id}", { params }));
    router.replace("/visitors");
    await queries.invalidateQueries({ queryKey: ["visitors"] });
  });
  return (
    <div className="grid gap-5">
      <Problem error={action.error} />
      <p>
        The name, contacts, photo and identity documents are deleted for good. Past visits stay in
        the reports, but no longer say who came.
      </p>
      <div className="flex flex-wrap gap-3">
        <Button look="danger" busy={action.busy} onClick={() => void action.run()}>
          Delete details
        </Button>
        <Button look="quiet" onClick={onCancel}>
          Keep them
        </Button>
      </div>
    </div>
  );
}

/** Sends the visitor a code. Whoever can read it out controls the number or address. */
function VerifyContact({
  visitorId,
  type,
  value,
  onVerified,
}: {
  visitorId: string;
  type: Schemas["ContactType"];
  value: string;
  onVerified: () => Promise<void>;
}) {
  const { session } = useSession();
  const me = useMe();
  const [challenge, setChallenge] = useState<string>();
  const tenant = me.data?.tenant.slug ?? "";
  const send = useAction(async () => {
    const body = { tenant, type, value };
    const sent = await unwrap(session.api.POST("/auth/visitor/challenge", { body }));
    setChallenge(sent.challenge_id);
  });
  const form = useForm(async ({ code = "" }) => {
    const { verification_token } = await unwrap(
      session.api.POST("/auth/visitor/verify", {
        body: { tenant, challenge_id: challenge!, code: code.replaceAll(" ", "") },
      }),
    );
    await unwrap(
      session.api.POST("/reception/visitors/{id}/contacts/{type}/verify", {
        params: { path: { id: visitorId, type } },
        body: { verification_token },
      }),
    );
    await onVerified();
  });
  if (!challenge) {
    return (
      <div className="grid gap-5">
        <Problem error={send.error} />
        <p>
          We send a code to <strong className="break-all">{value}</strong>. Ask the visitor to read
          it out.
        </p>
        <div>
          <Button busy={send.busy} onClick={() => void send.run()}>
            Send code
          </Button>
        </div>
      </div>
    );
  }
  return (
    <form onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error ?? send.error} />
      <CodeField label="Code" hint={`Sent to ${value}. It works for 10 minutes.`} />
      <div className="flex flex-wrap gap-3">
        <Button type="submit" busy={form.busy}>
          Verify
        </Button>
        <Button look="quiet" busy={send.busy} onClick={() => void send.run()}>
          Send a new code
        </Button>
      </div>
    </form>
  );
}
