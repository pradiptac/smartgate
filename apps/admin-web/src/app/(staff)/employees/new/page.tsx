import type { Metadata } from "next";

import { NewEmployee } from "@/components/employee";

export const metadata: Metadata = { title: "Add an employee, GatePass administration" };

export default function Page() {
  return <NewEmployee />;
}
