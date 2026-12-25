"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useForm, useWatch } from "react-hook-form";

import type { Schemas } from "@gatepass/api-client";
import { Button, Checkbox, Field, Problem, Select, useAction } from "@gatepass/web-ui";

import { optional, showProblems, text, z } from "./form";
import type { Units } from "./units";

const schema = z.object({
  full_name: text("a name"),
  designation: optional(),
  employee_code: optional(40),
  work_email: optional(254),
  work_mobile: optional(30),
  company_id: z.string().min(1, "Choose a company."),
  department_id: z.string().transform((value) => value || null),
  main_location: z.string(),
  other_locations: z.array(z.string()),
  accepts_visitors: z.boolean(),
  invite: z.boolean(),
});
type Input = z.input<typeof schema>;
type Output = z.output<typeof schema>;

export type EmployeeDetails = Schemas["EmployeeFields"];

/** Adds somebody, or changes their details when there is a `person`. */
export function EmployeeForm({
  units,
  person,
  readOnly = false,
  onSave,
}: {
  units: Units;
  person?: Schemas["Employee"];
  readOnly?: boolean;
  onSave: (details: EmployeeDetails, invite: boolean) => Promise<void>;
}) {
  const companies = choices(units.companies, person?.company_id);
  const form = useForm<Input, unknown, Output>({
    resolver: zodResolver(schema),
    defaultValues: {
      full_name: person?.full_name ?? "",
      designation: person?.designation ?? "",
      employee_code: person?.employee_code ?? "",
      work_email: person?.work_email ?? "",
      work_mobile: person?.work_mobile ?? "",
      company_id: person?.company_id ?? (companies.length === 1 ? companies[0]!.id : ""),
      department_id: person?.department_id ?? "",
      main_location: person?.location_ids?.[0] ?? "",
      other_locations: person?.location_ids?.slice(1) ?? [],
      accepts_visitors: person?.accepts_visitors ?? true,
      invite: !person,
    },
  });
  const { errors } = form.formState;
  const [companyId, main] = useWatch({
    control: form.control,
    name: ["company_id", "main_location"],
  });
  const save = useAction(async ({ main_location, other_locations, invite, ...rest }: Output) => {
    const others = other_locations.filter((id) => id !== main_location);
    const location_ids = main_location ? [main_location, ...others] : [];
    try {
      await onSave({ ...rest, location_ids }, invite);
    } catch (error) {
      showProblems<Input>(
        error,
        [
          "full_name",
          "designation",
          "employee_code",
          "work_email",
          "work_mobile",
          "company_id",
          "department_id",
        ],
        form.setError,
      );
      throw error;
    }
  });

  const locations = choices(units.locations, ...(person?.location_ids ?? []));
  const others = locations.filter((l) => main && l.id !== main);
  const departments = choices(units.departments, person?.department_id).filter(
    (d) => d.company_id === companyId,
  );
  return (
    <form
      noValidate
      onSubmit={(event) => void form.handleSubmit((values) => save.run(values))(event)}
    >
      <fieldset disabled={readOnly} className="grid gap-5">
        <Problem error={save.error} />
        <Field
          label="Full name"
          problem={errors.full_name?.message}
          {...form.register("full_name")}
        />
        <div className="grid gap-5 sm:grid-cols-2">
          <Field
            label="Designation (optional)"
            hint="Visitors see it next to the name."
            problem={errors.designation?.message}
            {...form.register("designation")}
          />
          <Field
            label="Employee code (optional)"
            hint="As in your HR records."
            problem={errors.employee_code?.message}
            {...form.register("employee_code")}
          />
          <Field
            label="Work email"
            hint="Used to sign in."
            type="email"
            problem={errors.work_email?.message}
            {...form.register("work_email")}
          />
          <Field
            label="Work mobile"
            hint="Used to sign in if there is no email."
            type="tel"
            problem={errors.work_mobile?.message}
            {...form.register("work_mobile")}
          />
          <Select
            label="Company"
            problem={errors.company_id?.message}
            {...form.register("company_id", { onChange: () => form.setValue("department_id", "") })}
          >
            <option value="">Choose a company</option>
            {companies.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
          <Select
            label="Department (optional)"
            problem={errors.department_id?.message}
            {...form.register("department_id")}
          >
            <option value="">None</option>
            {departments.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </Select>
          <Select label="Main location" {...form.register("main_location")}>
            <option value="">None</option>
            {locations.map((l) => (
              <option key={l.id} value={l.id}>
                {l.name}
              </option>
            ))}
          </Select>
        </div>
        {others.length > 0 && (
          <fieldset>
            <legend className="font-semibold">Also works at</legend>
            <div className="grid sm:grid-cols-2">
              {others.map((l) => (
                <Checkbox
                  key={l.id}
                  label={l.name}
                  value={l.id}
                  {...form.register("other_locations")}
                />
              ))}
            </div>
          </fieldset>
        )}
        <Checkbox
          label="Visitors can ask to meet this person"
          hint="Turn this off to leave them out of the search on the visitor page."
          {...form.register("accepts_visitors")}
        />
        {!person && (
          <Checkbox
            label="Send an invitation to join"
            hint="Goes to the work email, or to the mobile number if there is none."
            {...form.register("invite")}
          />
        )}
        {!readOnly && (
          <div>
            <Button type="submit" busy={save.busy}>
              {person ? "Save changes" : "Add employee"}
            </Button>
          </div>
        )}
      </fieldset>
    </form>
  );
}

/** What can be chosen: whatever is active, and what is chosen already. */
function choices<T extends { id: string; status: string }>(
  all: T[],
  ...chosen: (string | null | undefined)[]
) {
  return all.filter((unit) => unit.status === "active" || chosen.includes(unit.id));
}
