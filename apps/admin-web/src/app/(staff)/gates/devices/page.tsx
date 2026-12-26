import type { Metadata } from "next";

import { GateDevices } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Gate devices, GatePass administration" };

export default function Page() {
  return (
    <>
      <h1 className="text-3xl">Gate devices</h1>
      <GateDevices />
    </>
  );
}
