import type { Metadata } from "next";

import { Visit } from "@/components/visit";

export const metadata: Metadata = { title: "Visit, GatePass reception" };

export default async function Page({ params }: PageProps<"/visits/[id]">) {
  return <Visit id={(await params).id} />;
}
