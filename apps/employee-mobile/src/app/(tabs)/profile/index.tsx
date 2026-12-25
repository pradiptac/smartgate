import { AccountDetails, Screen, Section } from "@gatepass/mobile-ui";

import { AlertsSetting } from "@/components/alerts";

export default function Profile() {
  return (
    <Screen>
      <Section title="Alerts on this phone">
        <AlertsSetting />
      </Section>
      <Section title="Your account">
        <AccountDetails />
      </Section>
    </Screen>
  );
}
