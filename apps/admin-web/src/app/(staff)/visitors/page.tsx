import type { Metadata } from "next";
import { Suspense } from "react";

import { Visitors } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Visitors, GatePass administration" };

export default function Page() {
  return (
    <Suspense>
      <Visitors />
    </Suspense>
  );
}
