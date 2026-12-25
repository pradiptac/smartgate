import type { Metadata } from "next";

import { Roles } from "@/components/role-list";

export const metadata: Metadata = { title: "Roles, GatePass administration" };

export default function Page() {
  return <Roles />;
}
