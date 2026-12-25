import type { Metadata } from "next";

import { Today } from "@/components/today";

export const metadata: Metadata = { title: "Today, GatePass reception" };

export default function Page() {
  return <Today />;
}
