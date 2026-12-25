import type { Metadata } from "next";

import { Invite } from "@/components/invite";

export const metadata: Metadata = { title: "Invite a visitor, GatePass administration" };

export default function Page() {
  return <Invite />;
}
