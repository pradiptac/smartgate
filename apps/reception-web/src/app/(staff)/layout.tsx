import type { ReactNode } from "react";

import { StaffApp, StaffPage } from "@gatepass/web-ui";

const pages = [
  { href: "/", label: "Today", permission: "gate.event.read" },
  { href: "/gate", label: "Gate", permission: "gate.scan" },
  { href: "/visits", label: "Visits", permission: "booking.read" },
  { href: "/passes", label: "Passes", permission: "pass.read" },
  { href: "/visitors", label: "Visitors", permission: "visitor.read" },
  { href: "/documents", label: "Documents to review", permission: "visitor.document.review" },
  { href: "/account", label: "Your account" },
];

/** Everything behind the sign-in. Moving between these pages keeps the session. */
export default function Layout({ children }: { children: ReactNode }) {
  return (
    <StaffApp app="Reception">
      <StaffPage app="Reception" pages={pages}>
        {children}
      </StaffPage>
    </StaffApp>
  );
}
