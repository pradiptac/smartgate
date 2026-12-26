import type { Metadata } from "next";

import { MessageWording } from "@/components/message-wording";

export const metadata: Metadata = { title: "What messages say, GatePass administration" };

export default function Page() {
  return <MessageWording />;
}
