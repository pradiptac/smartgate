import type { Metadata } from "next";

import { Plan } from "@/components/plan";

export const metadata: Metadata = { title: "Plan and data, GatePass administration" };

export default function Page() {
  return <Plan />;
}
