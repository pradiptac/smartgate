import type { Metadata } from "next";

import { StartVisit } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Start a visit, GatePass administration" };

export default async function Page({ params }: PageProps<"/visitors/[id]/visit">) {
  const { id } = await params;
  return <StartVisit visitorId={id} />;
}
