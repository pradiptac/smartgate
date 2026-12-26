import { Stack } from "expo-router";

import type { Text } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";
import { tabHeaders } from "@gatepass/mobile-ui";

/** A tab with its own native header. */
export function TabStack({ title }: { title: Text }) {
  const { t } = useWords();
  return (
    <Stack screenOptions={tabHeaders}>
      <Stack.Screen name="index" options={{ title: t(title) }} />
    </Stack>
  );
}
