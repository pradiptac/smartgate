import type { Metadata } from "next";
import { Suspense } from "react";

import { Visits } from "@/components/visits";

export const metadata: Metadata = { title: "Your visitors, GatePass administration" };

export default function Page() {
  return (
    <Suspense>
      <Visits />
    </Suspense>
  );
}
