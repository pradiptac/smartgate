import type { Metadata } from "next";

import { Visitor } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Visitor, GatePass administration" };

export default async function Page({ params }: PageProps<"/visitors/[id]">) {
  const { id } = await params;
  return <Visitor id={id} />;
}
