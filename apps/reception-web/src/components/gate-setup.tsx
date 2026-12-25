"use client";

import { useQueryClient } from "@tanstack/react-query";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, buttonLook, Field, Problem, Select, useCan, useForm } from "@gatepass/web-ui";
import Link from "next/link";

type Stations = {
  device_status: "pending" | "active" | "revoked" | null;
  items: Schemas["Station"][];
};

/** Passes are scanned only with devices that a supervisor has approved for the gate. */
export function GateNotReady({ stations }: { stations: Stations }) {
  const can = useCan();
  if (stations.items.length === 0) {
    return (
      <Notice title="No gate is assigned to you">
        <p>Ask an administrator to give you a gate, and check that the gate is in use.</p>
      </Notice>
    );
  }
  if (stations.device_status === "pending" || stations.device_status === "active") {
    const pending = stations.device_status === "pending";
    return (
      <Notice title={pending ? "Waiting for approval" : "This browser may not scan at your gate"}>
        <p>
          {pending
            ? "A supervisor has to approve this browser for a gate. This page goes on by itself when they have."
            : "A supervisor can approve it for the gate where you work."}
        </p>
        {can("device.manage") && (
          <p className="mt-5">
            <Link href="/gate/devices" className={buttonLook()}>
              Open devices
            </Link>
          </p>
        )}
      </Notice>
    );
  }
  return (
    <Notice title="Set up this browser for scanning">
      <p>
        Passes are scanned only on devices that a supervisor has approved. You do this once for each
        browser.
      </p>
      <Register stations={stations.items} />
    </Notice>
  );
}

function Notice({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="mt-8 max-w-xl rounded-2xl border border-line bg-card p-6 sm:p-8">
      <h2 className="text-2xl">{title}</h2>
      <div className="mt-3">{children}</div>
    </section>
  );
}

function Register({ stations }: { stations: Schemas["Station"][] }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const locations = [...new Map(stations.map((s) => [s.location_id, s.location_name]))];
  const form = useForm(async ({ name = "", location_id = locations[0]![0] }) => {
    await unwrap(
      session.api.POST("/gate/devices/register", { body: { name, platform: "web", location_id } }),
    );
    await Promise.all([
      queries.invalidateQueries({ queryKey: ["stations"] }),
      queries.invalidateQueries({ queryKey: ["devices"] }),
    ]);
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <form noValidate onSubmit={form.onSubmit} className="mt-5 grid gap-5">
      <Problem error={form.error} />
      <Field
        label="Name of this device"
        hint="So that the supervisor recognizes it, for example Front desk, left"
        name="name"
        maxLength={80}
        problem={problems.name}
      />
      {locations.length > 1 && (
        <Select label="Location" name="location_id" problem={problems.location_id}>
          {locations.map(([id, name]) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </Select>
      )}
      <div>
        <Button type="submit" busy={form.busy}>
          Ask for approval
        </Button>
      </div>
    </form>
  );
}
