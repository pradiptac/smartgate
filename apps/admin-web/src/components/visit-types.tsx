"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Tags } from "lucide-react";
import { useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Checkbox,
  Dialog,
  Field,
  Problem,
  useForm,
  ListState,
  SectionTitle,
} from "@gatepass/web-ui";

type VisitType = Schemas["VisitorCategory"];

/** What visitors can choose when they book, and which of it needs an identity document. */
export function VisitTypes() {
  const { session } = useSession();
  const [open, setOpen] = useState<{ type?: VisitType }>();
  const types = useQuery({
    queryKey: ["visit-types"],
    queryFn: () => unwrap(session.api.GET("/admin/visitor-categories")),
  });
  const close = () => setOpen(undefined);
  return (
    <section aria-labelledby="visit-types" className="mt-10">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <SectionTitle id="visit-types" icon={Tags}>
          Types of visit
        </SectionTitle>
        <Button look="quiet" onClick={() => setOpen({})}>
          Add type of visit
        </Button>
      </div>
      <Problem error={types.error} />
      <ListState
        icon={Tags}
        className="mt-3"
        loading={types.isPending && "Loading types of visit"}
        empty={
          types.data?.items.length === 0 &&
          "No types yet, so nobody is asked for one, and everybody needs an identity document."
        }
      />
      {types.data && types.data.items.length > 0 && (
        <ul className="rows mt-3">
          {types.data.items.map((type) => (
            <li key={type.id} className="flex items-center justify-between gap-4 px-4 py-3">
              <div className={type.status === "active" ? "" : "text-muted"}>
                <p className="font-semibold">{type.name}</p>
                <p className="text-sm text-muted">
                  {type.requires_document
                    ? "Needs an identity document"
                    : "No identity document needed"}
                  {type.status === "inactive" && ". No longer offered"}
                </p>
              </div>
              <Button look="quiet" onClick={() => setOpen({ type })}>
                Edit<span className="sr-only"> {type.name}</span>
              </Button>
            </li>
          ))}
        </ul>
      )}
      {open && (
        <Dialog
          title={open.type ? `Edit ${open.type.name}` : "Add a type of visit"}
          onClose={close}
        >
          <VisitTypeForm type={open.type} onDone={close} />
        </Dialog>
      )}
    </section>
  );
}

function VisitTypeForm({ type, onDone }: { type?: VisitType; onDone: () => void }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const form = useForm(async (values) => {
    const body = {
      name: values.name ?? "",
      requires_document: values.requires_document === "on",
      status: !type || values.offered === "on" ? ("active" as const) : ("inactive" as const),
    };
    await unwrap(
      type
        ? session.api.PUT("/admin/visitor-categories/{id}", {
            params: { path: { id: type.id } },
            body,
          })
        : session.api.POST("/admin/visitor-categories", { body }),
    );
    await queries.invalidateQueries({ queryKey: ["visit-types"] });
    onDone();
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-4">
      <Problem error={form.error} />
      <Field
        label="Name"
        hint="Visitors read it, for example: Delivery."
        name="name"
        defaultValue={type?.name}
        maxLength={120}
        autoComplete="off"
        problem={problems.name}
      />
      <Checkbox
        label="Visitors need an identity document"
        hint="Without one, reception checks who somebody is when they arrive."
        name="requires_document"
        defaultChecked={type?.requires_document ?? true}
      />
      {type && (
        <Checkbox
          label="Offer it for new visits"
          hint="Visits that already have this type keep it."
          name="offered"
          defaultChecked={type.status === "active"}
        />
      )}
      <div>
        <Button type="submit" busy={form.busy}>
          {type ? "Save changes" : "Add type of visit"}
        </Button>
      </div>
    </form>
  );
}
