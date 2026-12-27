import { NativeTabs } from "expo-router/native-tabs";

import { colors } from "@gatepass/design-tokens";

import { useNotifications, usePending } from "@/visits";

export default function TabsLayout() {
  const pending = usePending();
  const unread = useNotifications().data?.pages[0]?.unread ?? 0;
  const { Trigger } = NativeTabs;
  return (
    <NativeTabs tintColor={colors.accent} badgeBackgroundColor={colors.danger}>
      <Trigger name="(home)">
        <Trigger.Icon sf="house.fill" md="home" />
        <Trigger.Label>Home</Trigger.Label>
      </Trigger>
      <Trigger name="requests">
        <Trigger.Icon sf="person.crop.circle.badge.questionmark.fill" md="how_to_reg" />
        <Trigger.Label>Requests</Trigger.Label>
        {pending.count && <Trigger.Badge>{pending.count}</Trigger.Badge>}
      </Trigger>
      <Trigger name="visitors">
        <Trigger.Icon sf="calendar" md="calendar_month" />
        <Trigger.Label>Visitors</Trigger.Label>
      </Trigger>
      <Trigger name="notifications">
        <Trigger.Icon sf="bell.fill" md="notifications" />
        <Trigger.Label>Notifications</Trigger.Label>
        {unread > 0 && <Trigger.Badge>{unread > 99 ? "99+" : String(unread)}</Trigger.Badge>}
      </Trigger>
      <Trigger name="profile">
        <Trigger.Icon sf="person.fill" md="person" />
        <Trigger.Label>Profile</Trigger.Label>
      </Trigger>
    </NativeTabs>
  );
}
