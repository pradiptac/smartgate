import { NativeTabs } from "expo-router/native-tabs";

import { colors } from "@gatepass/design-tokens";
import { useWords } from "@gatepass/language/react";
import { useCan } from "@gatepass/mobile-ui";

export default function TabsLayout() {
  const { t } = useWords();
  const can = useCan();
  const { Trigger } = NativeTabs;
  return (
    <NativeTabs tintColor={colors.accent}>
      <Trigger name="(gate)">
        <Trigger.Icon sf="qrcode.viewfinder" md="qr_code_scanner" />
        <Trigger.Label>{t("Gate")}</Trigger.Label>
      </Trigger>
      <Trigger name="inside">
        <Trigger.Icon sf="person.2.fill" md="groups" />
        <Trigger.Label>{t("Inside")}</Trigger.Label>
      </Trigger>
      <Trigger name="activity" hidden={!can("gate.event.read")}>
        <Trigger.Icon sf="list.bullet" md="list" />
        <Trigger.Label>{t("Activity")}</Trigger.Label>
      </Trigger>
      <Trigger name="emergency" hidden={!can("emergency.read")}>
        <Trigger.Icon sf="light.beacon.max.fill" md="emergency" />
        <Trigger.Label>{t("Emergency")}</Trigger.Label>
      </Trigger>
      <Trigger name="profile">
        <Trigger.Icon sf="person.fill" md="person" />
        <Trigger.Label>{t("Profile")}</Trigger.Label>
      </Trigger>
    </NativeTabs>
  );
}
