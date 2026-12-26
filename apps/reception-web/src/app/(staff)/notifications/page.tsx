import type { Metadata } from "next";

import { Notifications } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Notifications, GatePass reception" };

export default function Page() {
  return <Notifications />;
}
