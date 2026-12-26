import type { ReactNode } from "react";

import { StaffApp, StaffPage } from "@gatepass/web-ui";

const pages = [
  { href: "/", label: "Today" },
  { href: "/gate", label: "Gate", permission: "gate.scan" },
  { href: "/visits", label: "Visits", permission: "booking.read" },
  { href: "/passes", label: "Passes", permission: "pass.read" },
  { href: "/visitors", label: "Visitors", permission: "visitor.read" },
  { href: "/documents", label: "Documents to review", permission: "visitor.document.review" },
  { href: "/reports", label: "Reports", permission: "report.read" },
  { href: "/notifications", label: "Notifications", counts: true },
  { href: "/account", label: "Your account" },
  {
    href: "/gate/activity",
    label: "Gate activity",
    permission: "gate.event.read",
    unlisted: true,
  },
  { href: "/gate/devices", label: "Gate devices", permission: "device.manage", unlisted: true },
  {
    href: "/emergency",
    label: "Emergency register",
    permission: "emergency.read",
    unlisted: true,
  },
  {
    href: "/visitors/new",
    label: "Register visitor",
    permission: "visitor.create",
    unlisted: true,
  },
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
