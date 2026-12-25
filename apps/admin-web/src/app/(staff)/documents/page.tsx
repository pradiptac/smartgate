import type { Metadata } from "next";

import { ReviewQueue } from "@gatepass/web-ui/desk";

export const metadata: Metadata = { title: "Documents to review, GatePass administration" };

export default function Page() {
  return <ReviewQueue />;
}
