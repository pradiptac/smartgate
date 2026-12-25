import { NativeTabs } from "expo-router/native-tabs";

import { colors } from "@gatepass/design-tokens";
import { useCan } from "@gatepass/mobile-ui";

export default function TabsLayout() {
  const can = useCan();
  const { Trigger } = NativeTabs;
  return (
    <NativeTabs tintColor={colors.green}>
      <Trigger name="(gate)">
        <Trigger.Icon sf="qrcode.viewfinder" md="qr_code_scanner" />
        <Trigger.Label>Gate</Trigger.Label>
      </Trigger>
      <Trigger name="inside">
        <Trigger.Icon sf="person.2.fill" md="groups" />
        <Trigger.Label>Inside</Trigger.Label>
      </Trigger>
      <Trigger name="activity" hidden={!can("gate.event.read")}>
        <Trigger.Icon sf="list.bullet" md="list" />
        <Trigger.Label>Activity</Trigger.Label>
      </Trigger>
      <Trigger name="emergency" hidden={!can("emergency.read")}>
        <Trigger.Icon sf="light.beacon.max.fill" md="emergency" />
        <Trigger.Label>Emergency</Trigger.Label>
      </Trigger>
      <Trigger name="profile">
        <Trigger.Icon sf="person.fill" md="person" />
        <Trigger.Label>Profile</Trigger.Label>
      </Trigger>
    </NativeTabs>
  );
}
