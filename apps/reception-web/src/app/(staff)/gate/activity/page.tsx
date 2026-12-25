import type { Metadata } from "next";
import { Suspense } from "react";

import { GateActivity } from "@gatepass/web-ui/desk";

import { GateHeading } from "@/components/gate-heading";

export const metadata: Metadata = { title: "Gate activity, GatePass reception" };

export default function Page() {
  return (
    <>
      <GateHeading title="Gate activity" />
      <Suspense>
        <GateActivity />
      </Suspense>
    </>
  );
}
