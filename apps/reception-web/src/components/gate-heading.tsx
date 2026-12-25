"use client";

import Link from "next/link";

import { useCan } from "@gatepass/web-ui";

/** Names a page about the gate and links to the others. */
export function GateHeading({ title = "Gate" }: { title?: string }) {
  const can = useCan();
  const links = [
    title !== "Gate" && can("gate.scan") && { href: "/gate", label: "Scan passes" },
    title !== "Gate activity" &&
      can("gate.event.read") && { href: "/gate/activity", label: "Activity" },
    title !== "Gate devices" && can("device.manage") && { href: "/gate/devices", label: "Devices" },
    can("emergency.read") && { href: "/emergency", label: "Emergency register" },
  ].filter((link) => link !== false);
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
      <h1 className="text-4xl">{title}</h1>
      <ul className="flex flex-wrap gap-x-6">
        {links.map(({ href, label }) => (
          <li key={href}>
            <Link href={href} className="inline-flex min-h-11 items-center text-green underline">
              {label}
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}
