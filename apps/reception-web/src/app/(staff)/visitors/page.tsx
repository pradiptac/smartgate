import type { Metadata } from "next";

import { Visitors } from "@/components/visitors";

export const metadata: Metadata = { title: "Visitors, GatePass reception" };

export default function Page() {
  return <Visitors />;
}
