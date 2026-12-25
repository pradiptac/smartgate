import type { Metadata } from "next";

import { Gates } from "@/components/gates";

export const metadata: Metadata = { title: "Gates, GatePass administration" };

export default function Page() {
  return <Gates />;
}
