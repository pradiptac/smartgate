import type { Metadata } from "next";

import { Settings } from "@/components/settings";

export const metadata: Metadata = { title: "Settings, GatePass administration" };

export default function Page() {
  return <Settings />;
}
