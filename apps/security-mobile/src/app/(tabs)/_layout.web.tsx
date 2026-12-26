import { TabList, Tabs, TabSlot, TabTrigger } from "expo-router/ui";
import { StyleSheet, Text } from "react-native";

import { colors } from "@gatepass/design-tokens";
import { useWords } from "@gatepass/language/react";

/** The tests run the app in a browser, which has no native tab bar. */
export default function TabsLayout() {
  const { t } = useWords();
  return (
    <Tabs>
      <TabSlot />
      <TabList style={styles.bar}>
        <TabTrigger name="(gate)" href="/">
          <Text style={styles.label}>{t("Gate")}</Text>
        </TabTrigger>
        <TabTrigger name="inside" href="/inside">
          <Text style={styles.label}>{t("Inside")}</Text>
        </TabTrigger>
        <TabTrigger name="activity" href="/activity">
          <Text style={styles.label}>{t("Activity")}</Text>
        </TabTrigger>
        <TabTrigger name="emergency" href="/emergency">
          <Text style={styles.label}>{t("Emergency")}</Text>
        </TabTrigger>
        <TabTrigger name="profile" href="/profile">
          <Text style={styles.label}>{t("Profile")}</Text>
        </TabTrigger>
      </TabList>
    </Tabs>
  );
}

const styles = StyleSheet.create({
  bar: { justifyContent: "space-around", backgroundColor: colors.card },
  label: { paddingVertical: 16, color: colors.ink },
});
