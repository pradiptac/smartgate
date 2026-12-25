import type { Metadata } from "next";

import { Today } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Today, GatePass reception" };

export default function Page() {
  return <Today scan />;
}
