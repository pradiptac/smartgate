import type { Metadata } from "next";

import { StartVisit } from "@/components/start-visit";

export const metadata: Metadata = { title: "Start a visit, GatePass reception" };

export default async function Page({ params }: PageProps<"/visitors/[id]/visit">) {
  return <StartVisit visitorId={(await params).id} />;
}
