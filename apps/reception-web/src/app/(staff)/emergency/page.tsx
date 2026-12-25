import type { Metadata } from "next";

import { EmergencyRegister } from "@/components/emergency";

export const metadata: Metadata = { title: "Emergency register, GatePass reception" };

export default function Page() {
  return <EmergencyRegister />;
}
