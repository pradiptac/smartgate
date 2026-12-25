import type { Metadata } from "next";

import { ReviewQueue } from "@/components/review";

export const metadata: Metadata = { title: "Documents to review, GatePass reception" };

export default function Page() {
  return <ReviewQueue />;
}
