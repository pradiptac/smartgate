import {
  Activity,
  Ban,
  Bell,
  Building2,
  CalendarDays,
  ChartColumn,
  CircleUser,
  Contact,
  DoorOpen,
  FileCheck,
  Gauge,
  Handshake,
  IdCard,
  KeyRound,
  LayoutDashboard,
  MessageSquare,
  ScanLine,
  ScrollText,
  Siren,
  SlidersHorizontal,
  Users,
} from "lucide-react";
import type { ReactNode } from "react";

import { StaffApp, StaffPage, type Destination } from "@gatepass/web-ui";

import { PlanNotice } from "@/components/plan-notice";

const pages: Destination[] = [
  { href: "/", icon: <LayoutDashboard aria-hidden />, label: "Dashboard" },
  {
    href: "/notifications",
    icon: <Bell aria-hidden />,
    label: "Notifications",
    corner: true,
    counts: true,
  },
  {
    href: "/hosting",
    icon: <Handshake aria-hidden />,
    label: "Your visitors",
    permission: "booking.read.own",
  },
  {
    href: "/visits",
    icon: <CalendarDays aria-hidden />,
    label: "All visits",
    permission: "booking.read",
    group: "Visits",
  },
  {
    href: "/visitors",
    icon: <Contact aria-hidden />,
    label: "Visitors",
    permission: "visitor.read",
    group: "Visits",
  },
  {
    href: "/visitors/new",
    label: "Register visitor",
    permission: "visitor.create",
    unlisted: true,
  },
  {
    href: "/documents",
    icon: <FileCheck aria-hidden />,
    label: "Documents to review",
    permission: "visitor.document.review",
    group: "Visits",
  },
  {
    href: "/passes",
    icon: <IdCard aria-hidden />,
    label: "Passes",
    permission: "pass.template.manage",
    group: "Visits",
  },
  {
    href: "/reports",
    icon: <ChartColumn aria-hidden />,
    label: "Reports",
    permission: "report.read",
    group: "Visits",
  },
  {
    href: "/restrictions",
    icon: <Ban aria-hidden />,
    label: "Restrictions",
    permission: "visitor.restrict",
    group: "Visits",
  },
  {
    href: "/gates",
    icon: <DoorOpen aria-hidden />,
    label: "All gates",
    permission: "organization.read",
    group: "Gates",
  },
  {
    href: "/gates/devices",
    icon: <ScanLine aria-hidden />,
    label: "Devices",
    permission: "device.manage",
    group: "Gates",
  },
  {
    href: "/gates/activity",
    icon: <Activity aria-hidden />,
    label: "Activity",
    permission: "gate.event.read",
    group: "Gates",
  },
  {
    href: "/emergency",
    icon: <Siren aria-hidden />,
    label: "Emergency register",
    permission: "emergency.read",
    group: "Gates",
  },
  {
    href: "/employees",
    icon: <Users aria-hidden />,
    label: "Employees",
    permission: "employee.read",
    group: "People",
  },
  {
    href: "/roles",
    icon: <KeyRound aria-hidden />,
    label: "Roles",
    permission: "role.read",
    group: "People",
  },
  {
    href: "/organization",
    icon: <Building2 aria-hidden />,
    label: "Organization",
    permission: "organization.read",
    group: "Setup",
  },
  {
    href: "/settings",
    icon: <SlidersHorizontal aria-hidden />,
    label: "Settings",
    permission: "settings.manage",
    group: "Setup",
  },
  {
    href: "/messages",
    icon: <MessageSquare aria-hidden />,
    label: "Messages",
    permission: "settings.manage",
    group: "Setup",
  },
  {
    href: "/plan",
    icon: <Gauge aria-hidden />,
    label: "Plan and data",
    permission: ["billing.manage", "tenant.export"],
    group: "Setup",
  },
  {
    href: "/audit",
    icon: <ScrollText aria-hidden />,
    label: "Audit log",
    permission: "audit.read",
    group: "Setup",
  },
  { href: "/account", icon: <CircleUser aria-hidden />, label: "Your account", corner: true },
];

/** Everything behind the sign-in. Moving between these pages keeps the session. */
export default function Layout({ children }: { children: ReactNode }) {
  return (
    <StaffApp app="Administration">
      <StaffPage app="Administration" pages={pages}>
        <PlanNotice />
        {children}
      </StaffPage>
    </StaffApp>
  );
}
