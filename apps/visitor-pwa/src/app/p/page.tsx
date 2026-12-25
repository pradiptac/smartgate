import type { Metadata } from "next";

import { VisitorPass } from "@/components/visitor-pass";

export const metadata: Metadata = { title: "Visitor pass" };

/** What the code on a pass opens. No organization can have the ID "p": it is too short. */
export default function Page() {
  return <VisitorPass />;
}
