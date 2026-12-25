"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Dialog, Field, Problem, Select, useAction } from "@gatepass/web-ui";

import { optional, showProblems, text, z } from "./form";
import type { Building, Company, Department, Floor, Location } from "./units";

/** What is being added, or changed when there is a `unit`. */
export type Draft =
  | { kind: "company"; unit?: Company }
  | { kind: "location"; parentId: string; unit?: Location }
  | { kind: "building"; parentId: string; unit?: Building }
  | { kind: "floor"; parentId: string; unit?: Floor }
  | { kind: "department"; parentId: string; unit?: Department };

/** One form for every kind. Fields that a kind does not have are hidden and not sent. */
const schema = z.object({
  name: text("a name"),
  legal_name: optional(200),
  code: optional(32),
  timezone: z.string(),
  line1: optional(200),
  line2: optional(200),
  city: optional(200),
  state: optional(200),
  postal_code: optional(200),
  level: z.coerce.number<string>("Enter a whole number.").int("Enter a whole number."),
  status: z.enum(["active", "inactive"]),
});
type Input = z.input<typeof schema>;
type Output = z.output<typeof schema>;

export function UnitDialog({ draft, onClose }: { draft: Draft; onClose: () => void }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const { kind, unit } = draft;
  const form = useForm<Input, unknown, Output>({
    resolver: zodResolver(schema),
    defaultValues: startValues(draft),
  });
  const { errors } = form.formState;
  const save = useAction(async (values: Output) => {
    try {
      await send(session.api, draft, values);
    } catch (error) {
      showProblems<Input>(error, ["name", "code", "timezone", "level", "status"], form.setError);
      throw error;
    }
    await queries.invalidateQueries({ queryKey: ["units"] });
    onClose();
  });
  const field = (name: keyof Input, label: string) => (
    <Field label={label} problem={errors[name]?.message} {...form.register(name)} />
  );
  return (
    <Dialog title={unit ? `Edit ${unit.name}` : `Add a ${kind}`} onClose={onClose}>
      <form
        noValidate
        onSubmit={(event) => void form.handleSubmit((values) => save.run(values))(event)}
        className="grid gap-5"
      >
        <Problem error={save.error} />
        {field("name", "Name")}
        {kind === "company" && field("legal_name", "Legal name (optional)")}
        {(kind === "location" || kind === "department") && field("code", "Code (optional)")}
        {kind === "floor" && (
          <Field
            label="Level"
            hint="The ground floor is 0. Basements are negative."
            inputMode="numeric"
            problem={errors.level?.message}
            {...form.register("level")}
          />
        )}
        {kind === "location" && (
          <>
            <Select
              label="Time zone"
              problem={errors.timezone?.message}
              {...form.register("timezone")}
            >
              {timeZones(unit?.timezone).map((zone) => (
                <option key={zone}>{zone}</option>
              ))}
            </Select>
            {field("line1", "Address (optional)")}
            {field("line2", "Address, second line (optional)")}
            <div className="grid gap-5 sm:grid-cols-2">
              {field("city", "City (optional)")}
              {field("postal_code", "PIN code (optional)")}
            </div>
            {field("state", "State (optional)")}
          </>
        )}
        {unit && (
          <Select
            label="Status"
            hint="Nobody can book or be placed in something inactive. Past visits keep it."
            problem={errors.status?.message}
            {...form.register("status")}
          >
            <option value="active">Active</option>
            <option value="inactive">Inactive</option>
          </Select>
        )}
        <div className="flex flex-wrap gap-3">
          <Button type="submit" busy={save.busy}>
            {unit ? "Save changes" : `Add ${kind}`}
          </Button>
          <Button look="quiet" onClick={onClose}>
            Cancel
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function startValues({ kind, unit }: Draft): Input {
  const location = kind === "location" ? unit : undefined;
  return {
    name: unit?.name ?? "",
    legal_name: (kind === "company" && unit?.legal_name) || "",
    code: ((kind === "location" || kind === "department") && unit?.code) || "",
    timezone: location?.timezone ?? Intl.DateTimeFormat().resolvedOptions().timeZone,
    line1: location?.address?.line1 ?? "",
    line2: location?.address?.line2 ?? "",
    city: location?.address?.city ?? "",
    state: location?.address?.state ?? "",
    postal_code: location?.address?.postal_code ?? "",
    level: String((kind === "floor" && unit?.level) || 0),
    status: unit?.status ?? "active",
  };
}

function timeZones(current?: string) {
  const own = Intl.DateTimeFormat().resolvedOptions().timeZone;
  return [...new Set([current ?? own, own, ...Intl.supportedValuesOf("timeZone")])];
}

type Api = ReturnType<typeof useSession>["session"]["api"];

async function send(api: Api, draft: Draft, values: Output) {
  const { name, status, code, legal_name, level, timezone, ...address } = values;
  const params = { path: { id: draft.unit?.id ?? "" } };
  switch (draft.kind) {
    case "company": {
      const body = { name, status, legal_name };
      return draft.unit
        ? unwrap(api.PUT("/admin/companies/{id}", { params, body }))
        : unwrap(api.POST("/admin/companies", { body }));
    }
    case "location": {
      const body = { name, status, code, timezone, address, company_id: draft.parentId };
      return draft.unit
        ? unwrap(api.PUT("/admin/locations/{id}", { params, body }))
        : unwrap(api.POST("/admin/locations", { body }));
    }
    case "building": {
      const body = { name, status, location_id: draft.parentId };
      return draft.unit
        ? unwrap(api.PUT("/admin/buildings/{id}", { params, body }))
        : unwrap(api.POST("/admin/buildings", { body }));
    }
    case "floor": {
      const body = { name, status, level, building_id: draft.parentId };
      return draft.unit
        ? unwrap(api.PUT("/admin/floors/{id}", { params, body }))
        : unwrap(api.POST("/admin/floors", { body }));
    }
    case "department": {
      const body = { name, status, code, company_id: draft.parentId };
      return draft.unit
        ? unwrap(api.PUT("/admin/departments/{id}", { params, body }))
        : unwrap(api.POST("/admin/departments", { body }));
    }
  }
}
