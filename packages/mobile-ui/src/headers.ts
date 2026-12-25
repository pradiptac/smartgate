import { colors } from "@gatepass/design-tokens";

/** How the native headers look, everywhere. */
export const headers = {
  headerTintColor: colors.green,
  headerTitleStyle: { color: colors.ink },
  headerStyle: { backgroundColor: colors.concrete },
  headerShadowVisible: false,
  headerBackButtonDisplayMode: "minimal",
  contentStyle: { backgroundColor: colors.concrete },
} as const;

/** The first screen of a tab. */
export const tabHeaders = {
  ...headers,
  headerLargeTitleEnabled: true,
  headerLargeStyle: { backgroundColor: colors.concrete },
  headerLargeTitleShadowVisible: false,
} as const;
