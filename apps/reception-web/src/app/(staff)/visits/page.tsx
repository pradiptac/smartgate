import type { Metadata } from "next";
import { Suspense } from "react";

import { Visits } from "@/components/visits";

export const metadata: Metadata = { title: "Visits, GatePass reception" };

export default function Page() {
  return (
    <Suspense>
      <Visits />
    </Suspense>
  );
}
