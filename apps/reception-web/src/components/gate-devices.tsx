"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Checkbox, Dialog, Problem, useAction } from "@gatepass/web-ui";

import { GateHeading } from "./gate";
import { day } from "./labels";
import { useStations } from "./stations";

type Device = Schemas["Device"];

const states: Record<Device["status"], string> = {
  pending: "Waits for approval",
  active: "Approved",
  revoked: "Revoked",
};
const platforms = { ios: "iPhone or iPad", android: "Android", web: "Browser" };

/** Which devices may scan, and at which gates. */
export function GateDevices() {
  const { session } = useSession();
  const [open, setOpen] = useState<{ device: Device; action: "approve" | "revoke" }>();
  const [all, setAll] = useState(false);
  const devices = useQuery({
    queryKey: ["devices"],
    queryFn: () => unwrap(session.api.GET("/gate/devices")),
    refetchInterval: 15_000,
  });
  const stations = useStations();
  const names = new Map(stations.data?.items.map((gate) => [gate.id, gate.name]));
  const order = { pending: 0, active: 1, revoked: 2 };
  const items = (devices.data?.items ?? []).toSorted((a, b) => order[a.status] - order[b.status]);
  const shown = items.filter((device) => all || device.status !== "revoked");
  const close = () => setOpen(undefined);
  return (
    <>
      <GateHeading title="Gate devices" />
      <p className="mt-3 max-w-xl">
        A device can scan only at the gates that you choose for it. Revoke a device that is lost or
        no longer used.
      </p>
      <div className="mt-6">
        <Problem error={devices.error ?? stations.error} />
      </div>
      <p role="status" className="text-muted">
        {devices.isPending && "Loading devices"}
        {devices.isSuccess &&
          shown.length === 0 &&
          "No devices yet. Open Gate in the browser that should scan, and ask for approval there."}
      </p>
      {shown.length > 0 && (
        <ul className="mt-2 divide-y divide-line border-y border-line bg-card">
          {shown.map((device) => (
            <li key={device.id} className="flex flex-wrap items-center gap-x-6 gap-y-3 px-4 py-3">
              <div className="min-w-0 flex-1 basis-64">
                <p className="font-semibold break-words">{device.name}</p>
                <p className="text-sm text-muted">
                  {platforms[device.platform]} at {device.location_name}, registered by{" "}
                  {device.registered_by} on {day(device.created_at)}
                </p>
                {device.status === "active" && (
                  <p className="text-sm">
                    Scans at{" "}
                    {device.gate_ids.map((id) => names.get(id) ?? "another gate").join(", ")}
                  </p>
                )}
              </div>
              <span
                className={`rounded-md border px-2 py-0.5 text-sm font-semibold ${
                  {
                    pending: "border-strap bg-strap/20",
                    active: "border-green bg-green-soft text-green-dark",
                    revoked: "border-line bg-concrete text-muted",
                  }[device.status]
                }`}
              >
                {states[device.status]}
              </span>
              {device.status !== "revoked" && (
                <div className="flex flex-wrap gap-3">
                  <Button
                    look={device.status === "pending" ? "primary" : "quiet"}
                    onClick={() => setOpen({ device, action: "approve" })}
                  >
                    {device.status === "pending" ? "Approve" : "Change gates"}
                    <span className="sr-only"> for {device.name}</span>
                  </Button>
                  <Button look="quiet" onClick={() => setOpen({ device, action: "revoke" })}>
                    Revoke<span className="sr-only"> {device.name}</span>
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      {items.some((device) => device.status === "revoked") && (
        <Checkbox
          label="Show revoked devices"
          checked={all}
          onChange={(event) => setAll(event.target.checked)}
        />
      )}
      {open?.action === "approve" && (
        <Dialog title={`Gates of ${open.device.name}`} onClose={close}>
          <Approve
            device={open.device}
            gates={(stations.data?.items ?? []).filter(
              (gate) => gate.location_id === open.device.location_id,
            )}
            onDone={close}
          />
        </Dialog>
      )}
      {open?.action === "revoke" && (
        <Dialog title={`Revoke ${open.device.name}?`} onClose={close}>
          <Revoke device={open.device} onDone={close} />
        </Dialog>
      )}
    </>
  );
}

function useDevicesChanged() {
  const queries = useQueryClient();
  return () =>
    Promise.all(
      ["devices", "stations"].map((name) => queries.invalidateQueries({ queryKey: [name] })),
    );
}

function Approve({
  device,
  gates,
  onDone,
}: {
  device: Device;
  gates: Schemas["Station"][];
  onDone: () => void;
}) {
  const { session } = useSession();
  const changed = useDevicesChanged();
  const [chosen, setChosen] = useState(
    device.status === "active" || gates.length !== 1 ? device.gate_ids : [gates[0]!.id],
  );
  const save = useAction(async () => {
    await unwrap(
      session.api.POST("/gate/devices/{id}/approve", {
        params: { path: { id: device.id } },
        body: { gate_ids: chosen },
      }),
    );
    await changed();
    onDone();
  });
  const problem = save.error instanceof ApiError ? save.error.fields.gate_ids : undefined;
  return (
    <div className="grid gap-5">
      <Problem error={save.error} />
      <fieldset>
        <legend className="font-semibold">Where may it scan?</legend>
        {gates.map((gate) => (
          <Checkbox
            key={gate.id}
            label={gate.name}
            checked={chosen.includes(gate.id)}
            onChange={(event) =>
              setChosen(
                event.target.checked
                  ? [...chosen, gate.id]
                  : chosen.filter((other) => other !== gate.id),
              )
            }
          />
        ))}
        {problem && <p className="text-sm text-danger">{problem}</p>}
      </fieldset>
      <div>
        <Button busy={save.busy} onClick={() => void save.run()}>
          {device.status === "pending" ? "Approve device" : "Save gates"}
        </Button>
      </div>
    </div>
  );
}

function Revoke({ device, onDone }: { device: Device; onDone: () => void }) {
  const { session } = useSession();
  const changed = useDevicesChanged();
  const revoke = useAction(async () => {
    await unwrap(
      session.api.POST("/gate/devices/{id}/revoke", { params: { path: { id: device.id } } }),
    );
    await changed();
    onDone();
  });
  return (
    <div className="grid gap-5">
      <Problem error={revoke.error} />
      <p>
        It stops scanning at once, and whoever uses it is signed out. It can&apos;t be approved
        again, only registered anew.
      </p>
      <div>
        <Button busy={revoke.busy} onClick={() => void revoke.run()}>
          Revoke device
        </Button>
      </div>
    </div>
  );
}
