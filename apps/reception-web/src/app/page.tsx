import { Account, StaffApp, StaffPage } from "@gatepass/web-ui";

export default function Home() {
  return (
    <StaffApp app="Reception">
      <StaffPage app="Reception">
        <Account />
      </StaffPage>
    </StaffApp>
  );
}
