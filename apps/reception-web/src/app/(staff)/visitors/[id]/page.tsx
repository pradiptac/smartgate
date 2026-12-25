import type { Metadata } from "next";

import { Visitor } from "@/components/visitor";

export const metadata: Metadata = { title: "Visitor, GatePass reception" };

export default async function Page({ params }: PageProps<"/visitors/[id]">) {
  const { id } = await params;
  return <Visitor id={id} />;
}
