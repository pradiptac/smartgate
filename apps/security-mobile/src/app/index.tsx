import { AccountDetails, Screen, SignedIn } from "@gatepass/mobile-ui";

export default function Home() {
  return (
    <SignedIn>
      <Screen>
        <AccountDetails />
      </Screen>
    </SignedIn>
  );
}
