import type { Metadata } from "next";
import { Suspense } from "react";

import { GateActivity } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Gate activity, GatePass administration" };

export default function Page() {
  return (
    <>
      <h1 className="text-3xl">Gate activity</h1>
      <Suspense>
        <GateActivity />
      </Suspense>
    </>
  );
}
