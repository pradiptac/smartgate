import {
  Bell,
  CalendarDays,
  ChartColumn,
  CircleUser,
  Contact,
  FileCheck,
  IdCard,
  LayoutDashboard,
  ScanLine,
} from "lucide-react";
import type { ReactNode } from "react";

import { StaffApp, StaffPage } from "@gatepass/web-ui";

const pages = [
  { href: "/", icon: <LayoutDashboard aria-hidden />, label: "Today" },
  { href: "/gate", icon: <ScanLine aria-hidden />, label: "Gate", permission: "gate.scan" },
  {
    href: "/visits",
    icon: <CalendarDays aria-hidden />,
    label: "Visits",
    permission: "booking.read",
  },
  { href: "/passes", icon: <IdCard aria-hidden />, label: "Passes", permission: "pass.read" },
  {
    href: "/visitors",
    icon: <Contact aria-hidden />,
    label: "Visitors",
    permission: "visitor.read",
  },
  {
    href: "/documents",
    icon: <FileCheck aria-hidden />,
    label: "Documents to review",
    permission: "visitor.document.review",
  },
  {
    href: "/reports",
    icon: <ChartColumn aria-hidden />,
    label: "Reports",
    permission: "report.read",
  },
  {
    href: "/notifications",
    icon: <Bell aria-hidden />,
    label: "Notifications",
    corner: true,
    counts: true,
  },
  { href: "/account", icon: <CircleUser aria-hidden />, label: "Your account", corner: true },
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
