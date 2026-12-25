import type { Metadata } from "next";

import { Visit } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Visit, GatePass administration" };

export default async function Page({ params }: PageProps<"/visits/[id]">) {
  const { id } = await params;
  return <Visit id={id} />;
}
