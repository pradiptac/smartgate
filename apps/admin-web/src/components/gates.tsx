"use client";

import { useQueryClient } from "@tanstack/react-query";
import { MapPin } from "lucide-react";
import { useState } from "react";

import { ApiError, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Dialog,
  Field,
  Problem,
  Select,
  useCan,
  useForm,
  PageLoading,
  SectionTitle,
} from "@gatepass/web-ui";

import { useUnits, type Gate, type Units } from "./units";

const directions: Record<Gate["gate_type"], string> = {
  both: "In and out",
  entry: "Only in",
  exit: "Only out",
};

/** Where people come in and go out, at each location. */
export function Gates() {
  const units = useUnits();
  const canManage = useCan()("gate.manage");
  const [open, setOpen] = useState<{ gate?: Gate }>();
  const close = () => setOpen(undefined);
  const locations = units.data?.locations ?? [];
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-3xl">Gates</h1>
        {canManage && locations.some((l) => l.status === "active") && (
          <Button onClick={() => setOpen({})}>Add gate</Button>
        )}
      </div>
      <p className="mt-3 max-w-prose text-muted">
        Passes are scanned at a gate. A device has to be approved for each gate where it scans.
      </p>
      <div className="mt-6">
        <Problem error={units.error} />
        {units.isPending && <PageLoading>Loading gates</PageLoading>}
      </div>
      {locations.map((location) => {
        const gates = units.data!.gates.filter((gate) => gate.location_id === location.id);
        return (
          <section key={location.id} aria-labelledby={location.id} className="mt-8">
            <SectionTitle id={location.id} icon={MapPin}>
              {location.name}
            </SectionTitle>
            {gates.length === 0 ? (
              <p className="mt-2 text-muted">No gates yet, so no pass can be scanned here.</p>
            ) : (
              <ul className="rows mt-3">
                {gates.map((gate) => (
                  <li key={gate.id} className="flex items-center justify-between gap-4 px-4 py-3">
                    <div className={gate.status === "active" ? "" : "text-muted"}>
                      <p className="font-semibold">{gate.name}</p>
                      <p className="text-sm text-muted">
                        {directions[gate.gate_type]}
                        {gate.status === "inactive" && ". Closed"}
                      </p>
                    </div>
                    {canManage && (
                      <Button look="quiet" onClick={() => setOpen({ gate })}>
                        Edit<span className="sr-only"> {gate.name}</span>
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </section>
        );
      })}
      {open && units.data && (
        <Dialog title={open.gate ? `Edit ${open.gate.name}` : "Add a gate"} onClose={close}>
          <GateForm gate={open.gate} units={units.data} onDone={close} />
        </Dialog>
      )}
    </>
  );
}

function GateForm({ gate, units, onDone }: { gate?: Gate; units: Units; onDone: () => void }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const form = useForm(async (values) => {
    const body = {
      name: values.name ?? "",
      gate_type: values.gate_type as Gate["gate_type"],
      location_id: gate?.location_id ?? values.location_id ?? "",
      status: (values.status ?? "active") as Gate["status"],
    };
    await unwrap(
      gate
        ? session.api.PUT("/admin/gates/{id}", { params: { path: { id: gate.id } }, body })
        : session.api.POST("/admin/gates", { body }),
    );
    await Promise.all(
      ["units", "stations"].map((name) => queries.invalidateQueries({ queryKey: [name] })),
    );
    onDone();
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      <Field
        label="Name"
        name="name"
        defaultValue={gate?.name}
        maxLength={120}
        autoComplete="off"
        problem={problems.name}
      />
      {!gate && (
        <Select label="Location" name="location_id" problem={problems.location_id}>
          {units.locations
            .filter((location) => location.status === "active")
            .map((location) => (
              <option key={location.id} value={location.id}>
                {location.name}
              </option>
            ))}
        </Select>
      )}
      <Select
        label="People can go"
        name="gate_type"
        defaultValue={gate?.gate_type}
        problem={problems.gate_type}
      >
        {Object.entries(directions).map(([value, name]) => (
          <option key={value} value={value}>
            {name}
          </option>
        ))}
      </Select>
      {gate && (
        <Select
          label="Status"
          hint="Nobody can scan at a closed gate."
          name="status"
          defaultValue={gate.status}
          problem={problems.status}
        >
          <option value="active">Open</option>
          <option value="inactive">Closed</option>
        </Select>
      )}
      <div>
        <Button type="submit" busy={form.busy}>
          {gate ? "Save changes" : "Add gate"}
        </Button>
      </div>
    </form>
  );
}
