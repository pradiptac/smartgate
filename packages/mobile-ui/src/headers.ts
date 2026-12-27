import { colors } from "@gatepass/design-tokens";

/** How the native headers look, everywhere. */
export const headers = {
  headerTintColor: colors.accent,
  headerTitleStyle: { color: colors.ink },
  headerStyle: { backgroundColor: colors.page },
  headerShadowVisible: false,
  headerBackButtonDisplayMode: "minimal",
  contentStyle: { backgroundColor: colors.page },
} as const;

/** The first screen of a tab. */
export const tabHeaders = {
  ...headers,
  headerLargeTitleEnabled: true,
  headerLargeStyle: { backgroundColor: colors.page },
  headerLargeTitleShadowVisible: false,
} as const;
