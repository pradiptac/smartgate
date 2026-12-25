import type { Metadata } from "next";

import { ImportEmployees } from "@/components/import-employees";

export const metadata: Metadata = { title: "Import employees, GatePass administration" };

export default function Page() {
  return <ImportEmployees />;
}
