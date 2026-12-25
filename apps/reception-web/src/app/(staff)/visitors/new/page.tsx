import type { Metadata } from "next";

import { NewVisitor } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Register a visitor, GatePass reception" };

export default function Page() {
  return <NewVisitor />;
}
