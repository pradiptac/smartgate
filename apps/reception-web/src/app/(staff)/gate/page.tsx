import type { Metadata } from "next";

import { GateDesk } from "@/components/gate";

export const metadata: Metadata = { title: "Gate, GatePass reception" };

export default function Page() {
  return <GateDesk />;
}
