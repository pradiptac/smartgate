import type { Metadata } from "next";
import { Suspense } from "react";

import { Hosting } from "@/components/hosting";

export const metadata: Metadata = { title: "Your visitors, GatePass administration" };

export default function Page() {
  return (
    <Suspense>
      <Hosting />
    </Suspense>
  );
}
