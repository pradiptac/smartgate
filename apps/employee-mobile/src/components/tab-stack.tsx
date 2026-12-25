import { Stack } from "expo-router";

import { colors } from "@gatepass/design-tokens";

import { headers } from "./headers";

/** A tab with its own native header. */
export const TabStack = ({ title }: { title: string }) => (
  <Stack
    screenOptions={{
      ...headers,
      headerLargeTitleEnabled: true,
      headerLargeStyle: { backgroundColor: colors.concrete },
      headerLargeTitleShadowVisible: false,
    }}
  >
    <Stack.Screen name="index" options={{ title }} />
  </Stack>
);
