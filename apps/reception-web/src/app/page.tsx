import { Account, StaffApp } from "@gatepass/web-ui";

export default function Home() {
  return (
    <StaffApp app="Reception">
      <Account app="Reception" />
    </StaffApp>
  );
}
