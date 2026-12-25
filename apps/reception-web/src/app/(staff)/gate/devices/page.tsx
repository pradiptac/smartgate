import type { Metadata } from "next";

import { GateDevices } from "@/components/gate-devices";

export const metadata: Metadata = { title: "Gate devices, GatePass reception" };

export default function Page() {
  return <GateDevices />;
}
