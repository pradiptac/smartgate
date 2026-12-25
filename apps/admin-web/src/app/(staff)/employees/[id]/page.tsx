import type { Metadata } from "next";

import { Employee } from "@/components/employee";

export const metadata: Metadata = { title: "Employee, GatePass administration" };

export default async function Page({ params }: PageProps<"/employees/[id]">) {
  const { id } = await params;
  return <Employee id={id} />;
}
