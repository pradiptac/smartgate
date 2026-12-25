import type { Metadata } from "next";

import { Account } from "@gatepass/web-ui";

export const metadata: Metadata = { title: "Your account, GatePass administration" };

export default function Page() {
  return <Account />;
}
