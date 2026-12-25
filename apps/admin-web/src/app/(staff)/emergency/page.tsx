import type { Metadata } from "next";

import { EmergencyRegister } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Emergency register, GatePass administration" };

export default function Page() {
  return <EmergencyRegister />;
}
