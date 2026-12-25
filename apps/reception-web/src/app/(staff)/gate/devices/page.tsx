import type { Metadata } from "next";

import { GateDevices } from "@gatepass/web-ui/desk";

import { GateHeading } from "@/components/gate-heading";

export const metadata: Metadata = { title: "Gate devices, GatePass reception" };

export default function Page() {
  return (
    <>
      <GateHeading title="Gate devices" />
      <GateDevices />
    </>
  );
}
