"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { Palette } from "lucide-react";
import { useEffect, useState } from "react";
import { useForm, useWatch } from "react-hook-form";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Checkbox,
  Dialog,
  Field,
  Problem,
  Select,
  useAction,
  PageLoading,
  SectionTitle,
} from "@gatepass/web-ui";

import { optional, showProblems, text, z } from "./form";

type Template = Schemas["PassTemplate"];
type Layout = Schemas["PassLayout"];

const sizes: Record<Layout["size"], string> = {
  card: "Card, 54 by 86 mm",
  label: "Label, 62 by 100 mm",
};

const details: Record<Layout["details"][number], string> = {
  organization: "Organization of the visitor",
  meeting_person: "Person to meet",
  department: "Department",
  location: "Location",
  category: "Type of visit",
  valid_until: "When the pass ends",
};

/** The designs of the visitor card, each shown as it will be printed. */
export function PassDesigns() {
  const { session } = useSession();
  const [edited, setEdited] = useState<Template | "new">();
  const designs = useQuery({
    queryKey: ["pass-templates"],
    queryFn: () => unwrap(session.api.GET("/admin/pass-templates")),
  });
  const items = designs.data?.items ?? [];
  const standard = designs.data?.standard;
  return (
    <section aria-labelledby="designs" className="mt-10">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <SectionTitle id="designs" icon={Palette}>
          Card designs
        </SectionTitle>
        {standard && <Button onClick={() => setEdited("new")}>Add design</Button>}
      </div>
      <Problem error={designs.error} />
      {designs.isPending && <PageLoading>Loading designs</PageLoading>}
      {standard && (
        <ul className="mt-5 flex flex-wrap gap-x-8 gap-y-10">
          {items.map((design) => (
            <li key={design.id} className="w-56">
              <Preview layout={design.layout} name={design.name} />
              <h3 className="mt-3 font-semibold break-words">{design.name}</h3>
              <p className="text-sm text-muted">
                {design.is_default ? "New passes use this design." : "Not in use for new passes."}
              </p>
              <div className="mt-2">
                <Button look="quiet" onClick={() => setEdited(design)}>
                  Edit<span className="sr-only"> {design.name}</span>
                </Button>
              </div>
            </li>
          ))}
          <li className="w-56">
            <Preview layout={standard} name="Standard" />
            <h3 className="mt-3 font-semibold">Standard</h3>
            <p className="text-sm text-muted">
              {items.some((design) => design.is_default)
                ? "Used if you choose no other design."
                : "New passes use this design."}
            </p>
          </li>
        </ul>
      )}
      {edited && standard && (
        <Editor
          design={edited === "new" ? undefined : edited}
          standard={standard}
          onClose={() => setEdited(undefined)}
        />
      )}
    </section>
  );
}

/** A card for an invented visitor. The server draws it, so it looks exactly like a print. */
function Preview({ layout, name }: { layout: Layout; name: string }) {
  const { session } = useSession();
  const image = useQuery({
    queryKey: ["pass-preview", layout],
    queryFn: () =>
      unwrap(session.api.POST("/admin/pass-templates/preview", { body: layout, parseAs: "text" })),
    placeholderData: keepPreviousData,
    staleTime: Infinity,
    retry: false,
  });
  return (
    <div className="min-h-88">
      {image.data ? (
        // eslint-disable-next-line @next/next/no-img-element -- it is drawn for this page only
        <img
          src={`data:image/svg+xml,${encodeURIComponent(image.data)}`}
          alt={`Example of a visitor card with the design ${name}`}
          className="w-full rounded-lg border border-line bg-card"
        />
      ) : (
        <p className="text-sm text-muted">
          {image.isError ? "The example can’t be shown." : "Drawing the example"}
        </p>
      )}
    </div>
  );
}

const hex = /^#[0-9a-f]{6}$/i;

const schema = z.object({
  name: text("a name", 60),
  is_default: z.boolean(),
  size: z.enum(["card", "label"]),
  heading: text("a heading", 24),
  own_color: z.boolean(),
  color: z.string().regex(hex, "Choose a colour."),
  show_photo: z.boolean(),
  details: z.array(z.string()).max(4, "Choose at most 4, or the card becomes too full."),
  note: optional(120),
});
type Input = z.input<typeof schema>;
type Output = z.output<typeof schema>;

const toLayout = (v: Input | Output): Layout => ({
  size: v.size,
  heading: v.heading.trim(),
  color: v.own_color ? v.color : null,
  show_photo: v.show_photo,
  details: (Object.keys(details) as Layout["details"]).filter((key) => v.details.includes(key)),
  note: v.note?.trim() || null,
});

function Editor({
  design,
  standard,
  onClose,
}: {
  design?: Template;
  standard: Layout;
  onClose: () => void;
}) {
  const { session } = useSession();
  const queries = useQueryClient();
  const start = design?.layout ?? standard;
  const form = useForm<Input, unknown, Output>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: design?.name ?? "",
      is_default: design?.is_default ?? true,
      ...start,
      own_color: start.color !== null,
      color: start.color ?? "#00604a",
      note: start.note ?? "",
    },
  });
  const { errors } = form.formState;
  const values = useWatch({ control: form.control }) as Input;
  const [shown, setShown] = useState(start);
  useEffect(() => {
    // A design that cannot be saved is not drawn.
    if (!schema.safeParse({ ...values, name: "x" }).success) return;
    const timer = setTimeout(() => setShown(toLayout(values)), 300);
    return () => clearTimeout(timer);
  }, [values]);
  const done = async () => {
    await queries.invalidateQueries({ queryKey: ["pass-templates"] });
    onClose();
  };
  const save = useAction(async (v: Output) => {
    const body = { name: v.name, is_default: v.is_default, layout: toLayout(v) };
    try {
      await unwrap(
        design
          ? session.api.PUT("/admin/pass-templates/{id}", {
              params: { path: { id: design.id } },
              body,
            })
          : session.api.POST("/admin/pass-templates", { body }),
      );
    } catch (error) {
      showProblems<Input>(error, ["name"], form.setError);
      throw error;
    }
    await done();
  });
  const [removing, setRemoving] = useState(false);
  const remove = useAction(async () => {
    await unwrap(
      session.api.DELETE("/admin/pass-templates/{id}", { params: { path: { id: design!.id } } }),
    );
    await done();
  });
  if (removing && design) {
    return (
      <Dialog title={`Delete the design ${design.name}?`} onClose={onClose}>
        <Problem error={remove.error} />
        <p>
          Passes that were issued with it can still be printed.
          {design.is_default && " New passes will use the standard design."}
        </p>
        <div className="mt-6 flex flex-wrap gap-3">
          <Button look="danger" busy={remove.busy} onClick={() => void remove.run()}>
            Delete design
          </Button>
          <Button look="quiet" onClick={() => setRemoving(false)}>
            Keep it
          </Button>
        </div>
      </Dialog>
    );
  }
  return (
    <Dialog wide title={design ? `Edit ${design.name}` : "Add a design"} onClose={onClose}>
      <form
        noValidate
        onSubmit={(event) => void form.handleSubmit((v) => save.run(v))(event)}
        className="grid gap-x-10 gap-y-5 md:grid-cols-[1fr_14rem]"
      >
        <div className="grid content-start gap-5">
          <Problem error={save.error} />
          <Field label="Name" problem={errors.name?.message} {...form.register("name")} />
          <Select label="Size" {...form.register("size")}>
            {Object.entries(sizes).map(([value, name]) => (
              <option key={value} value={value}>
                {name}
              </option>
            ))}
          </Select>
          <Field
            label="Heading"
            hint="For example Visitor or Contractor."
            problem={errors.heading?.message}
            {...form.register("heading")}
          />
          <div>
            <Checkbox
              label="Use another colour than your brand colour"
              {...form.register("own_color")}
            />
            {values.own_color && (
              <Field
                label="Colour of the band"
                type="color"
                problem={errors.color?.message}
                {...form.register("color")}
              />
            )}
          </div>
          <Checkbox
            label="Show the photo of the visitor"
            hint="Reception takes it. Without one, the code is in the middle."
            {...form.register("show_photo")}
          />
          <fieldset>
            <legend className="font-semibold">Lines below the name, at most 4</legend>
            {Object.entries(details).map(([value, name]) => (
              <Checkbox key={value} label={name} value={value} {...form.register("details")} />
            ))}
            {errors.details && <p className="text-sm text-danger">{errors.details.message}</p>}
          </fieldset>
          <Field
            label="Note at the bottom (optional)"
            hint="For example: wear this card so that others can see it."
            maxLength={120}
            problem={errors.note?.message}
            {...form.register("note")}
          />
          <Checkbox label="Use this design for new passes" {...form.register("is_default")} />
        </div>
        <div className="md:sticky md:top-0 md:self-start">
          <Preview layout={shown} name={design?.name ?? "that you are making"} />
        </div>
        <div className="flex flex-wrap gap-3 md:col-span-2">
          <Button type="submit" busy={save.busy}>
            Save design
          </Button>
          {design && (
            <Button look="quiet" onClick={() => setRemoving(true)}>
              Delete design
            </Button>
          )}
          <Button look="quiet" onClick={onClose}>
            Cancel
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
