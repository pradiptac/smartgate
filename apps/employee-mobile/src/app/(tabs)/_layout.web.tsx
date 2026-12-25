import { TabList, Tabs, TabSlot, TabTrigger } from "expo-router/ui";
import { StyleSheet, Text } from "react-native";

import { colors } from "@gatepass/design-tokens";

/** The tests run the app in a browser, which has no native tab bar. */
export default function TabsLayout() {
  return (
    <Tabs>
      <TabSlot />
      <TabList style={styles.bar}>
        <TabTrigger name="(home)" href="/">
          <Text style={styles.label}>Home</Text>
        </TabTrigger>
        <TabTrigger name="requests" href="/requests">
          <Text style={styles.label}>Requests</Text>
        </TabTrigger>
        <TabTrigger name="visitors" href="/visitors">
          <Text style={styles.label}>Visitors</Text>
        </TabTrigger>
        <TabTrigger name="notifications" href="/notifications">
          <Text style={styles.label}>Notifications</Text>
        </TabTrigger>
        <TabTrigger name="profile" href="/profile">
          <Text style={styles.label}>Profile</Text>
        </TabTrigger>
      </TabList>
    </Tabs>
  );
}

const styles = StyleSheet.create({
  bar: { justifyContent: "space-around", backgroundColor: colors.card },
  label: { paddingVertical: 16, color: colors.ink },
});
