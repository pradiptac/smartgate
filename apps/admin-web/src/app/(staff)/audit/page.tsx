import type { Metadata } from "next";
import { Suspense } from "react";

import { AuditLog } from "@/components/audit-log";

export const metadata: Metadata = { title: "Audit log, GatePass administration" };

export default function Page() {
  return (
    <Suspense>
      <AuditLog />
    </Suspense>
  );
}
