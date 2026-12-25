import type { Metadata } from "next";
import { Suspense } from "react";

import { GateActivity } from "@/components/gate-activity";

export const metadata: Metadata = { title: "Gate activity, GatePass reception" };

export default function Page() {
  return (
    <Suspense>
      <GateActivity />
    </Suspense>
  );
}
