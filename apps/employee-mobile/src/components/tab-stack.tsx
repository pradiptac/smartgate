import { Stack } from "expo-router";

import { tabHeaders } from "@gatepass/mobile-ui";

/** A tab with its own native header. */
export const TabStack = ({ title }: { title: string }) => (
  <Stack screenOptions={tabHeaders}>
    <Stack.Screen name="index" options={{ title }} />
  </Stack>
);
