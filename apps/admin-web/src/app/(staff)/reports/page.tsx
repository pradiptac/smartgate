import type { Metadata } from "next";
import { Suspense } from "react";

import { Reports } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Reports, GatePass administration" };

export default function Page() {
  return (
    <Suspense>
      <Reports />
    </Suspense>
  );
}
