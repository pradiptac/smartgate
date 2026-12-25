import type { Metadata } from "next";

import { Visitors } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Visitors, GatePass reception" };

export default function Page() {
  return <Visitors />;
}
