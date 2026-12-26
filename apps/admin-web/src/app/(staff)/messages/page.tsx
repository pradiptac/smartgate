import type { Metadata } from "next";
import { Suspense } from "react";

import { MessageLog } from "@/components/message-log";

export const metadata: Metadata = { title: "Messages, GatePass administration" };

export default function Page() {
  return (
    <Suspense>
      <MessageLog />
    </Suspense>
  );
}
