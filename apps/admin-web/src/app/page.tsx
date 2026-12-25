import { Account, StaffApp } from "@gatepass/web-ui";

export default function Home() {
  return (
    <StaffApp app="Administration">
      <Account app="Administration" />
    </StaffApp>
  );
}
