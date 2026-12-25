import type { ReactNode } from "react";

import { StaffApp, StaffPage } from "@gatepass/web-ui";

const pages = [
  { href: "/visits", label: "Your visitors", permission: "booking.read.own" },
  { href: "/employees", label: "Employees", permission: "employee.read" },
  { href: "/passes", label: "Passes", permission: "pass.template.manage" },
  { href: "/restrictions", label: "Restrictions", permission: "visitor.restrict" },
  { href: "/organization", label: "Organization", permission: "organization.read" },
  { href: "/", label: "Your account" },
];

/** Everything behind the sign-in. Moving between these pages keeps the session. */
export default function Layout({ children }: { children: ReactNode }) {
  return (
    <StaffApp app="Administration">
      <StaffPage app="Administration" pages={pages}>
        {children}
      </StaffPage>
    </StaffApp>
  );
}
