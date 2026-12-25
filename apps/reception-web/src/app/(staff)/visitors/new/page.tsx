import type { Metadata } from "next";

import { NewVisitor } from "@/components/visitor-form";

export const metadata: Metadata = { title: "Register a visitor, GatePass reception" };

export default function Page() {
  return <NewVisitor />;
}
