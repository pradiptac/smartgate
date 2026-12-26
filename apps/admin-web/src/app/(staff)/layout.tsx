import type { ReactNode } from "react";

import { StaffApp, StaffPage, type Destination } from "@gatepass/web-ui";

import { PlanNotice } from "@/components/plan-notice";

const pages: Destination[] = [
  { href: "/", label: "Dashboard" },
  { href: "/notifications", label: "Notifications", counts: true },
  { href: "/hosting", label: "Your visitors", permission: "booking.read.own" },
  { href: "/visits", label: "All visits", permission: "booking.read", group: "Visits" },
  { href: "/visitors", label: "Visitors", permission: "visitor.read", group: "Visits" },
  {
    href: "/visitors/new",
    label: "Register visitor",
    permission: "visitor.create",
    unlisted: true,
  },
  {
    href: "/documents",
    label: "Documents to review",
    permission: "visitor.document.review",
    group: "Visits",
  },
  { href: "/passes", label: "Passes", permission: "pass.template.manage", group: "Visits" },
  { href: "/reports", label: "Reports", permission: "report.read", group: "Visits" },
  {
    href: "/restrictions",
    label: "Restrictions",
    permission: "visitor.restrict",
    group: "Visits",
  },
  { href: "/gates", label: "Gates", permission: "organization.read", group: "Gates" },
  { href: "/gates/devices", label: "Devices", permission: "device.manage", group: "Gates" },
  { href: "/gates/activity", label: "Activity", permission: "gate.event.read", group: "Gates" },
  {
    href: "/emergency",
    label: "Emergency register",
    permission: "emergency.read",
    group: "Gates",
  },
  { href: "/employees", label: "Employees", permission: "employee.read", group: "People" },
  { href: "/roles", label: "Roles", permission: "role.read", group: "People" },
  {
    href: "/organization",
    label: "Organization",
    permission: "organization.read",
    group: "Setup",
  },
  { href: "/settings", label: "Settings", permission: "settings.manage", group: "Setup" },
  { href: "/messages", label: "Messages", permission: "settings.manage", group: "Setup" },
  {
    href: "/plan",
    label: "Plan and data",
    permission: ["billing.manage", "tenant.export"],
    group: "Setup",
  },
  { href: "/audit", label: "Audit log", permission: "audit.read", group: "Setup" },
  { href: "/account", label: "Your account", group: "You" },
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
