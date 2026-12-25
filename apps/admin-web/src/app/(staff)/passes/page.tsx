import type { Metadata } from "next";
import { Suspense } from "react";

import { Passes } from "@/components/passes";

export const metadata: Metadata = { title: "Passes, GatePass administration" };

export default function Page() {
  return (
    <Suspense>
      <Passes />
    </Suspense>
  );
}
