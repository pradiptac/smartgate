import type { Metadata } from "next";

import { Employees } from "@/components/employees";

export const metadata: Metadata = { title: "Employees, GatePass administration" };

export default function Page() {
  return <Employees />;
}
