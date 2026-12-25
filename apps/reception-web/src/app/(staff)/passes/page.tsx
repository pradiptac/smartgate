import type { Metadata } from "next";
import { Suspense } from "react";

import { Passes } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Passes, GatePass reception" };

export default function Page() {
  return (
    <Suspense>
      <Passes />
    </Suspense>
  );
}
