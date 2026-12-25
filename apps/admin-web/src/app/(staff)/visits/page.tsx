import type { Metadata } from "next";
import { Suspense } from "react";

import { Visits } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Visits, GatePass administration" };

export default function Page() {
  return (
    <Suspense>
      <Visits />
    </Suspense>
  );
}
