import { useState, type ReactNode } from "react";
import { RefreshControl, ScrollView, StyleSheet } from "react-native";

import { colors } from "@gatepass/design-tokens";

/** Pulling a list down loads it again. */
export function useRefresh(refresh?: () => Promise<unknown>) {
  const [refreshing, setRefreshing] = useState(false);
  if (!refresh) return undefined;
  const run = () => {
    setRefreshing(true);
    void refresh().finally(() => setRefreshing(false));
  };
  return <RefreshControl refreshing={refreshing} onRefresh={run} tintColor={colors.green} />;
}

/** The scrolling content of a screen under a native header. */
export function Screen({
  children,
  refresh,
}: {
  children: ReactNode;
  refresh?: () => Promise<unknown>;
}) {
  const control = useRefresh(refresh);
  return (
    <ScrollView
      style={screen.background}
      contentContainerStyle={screen.content}
      contentInsetAdjustmentBehavior="automatic"
      automaticallyAdjustKeyboardInsets
      keyboardShouldPersistTaps="handled"
      refreshControl={control}
    >
      {children}
    </ScrollView>
  );
}

export const screen = StyleSheet.create({
  background: { flex: 1, backgroundColor: colors.concrete },
  content: {
    padding: 16,
    paddingBottom: 40,
    gap: 20,
    maxWidth: 640,
    width: "100%",
    alignSelf: "center",
  },
});
