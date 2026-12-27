import Constants, { ExecutionEnvironment } from "expo-constants";
import { isDevice } from "expo-device";
import * as Notifications from "expo-notifications";
import { AndroidImportance } from "expo-notifications";
import * as SecureStore from "expo-secure-store";

import { unwrap, type Session } from "@gatepass/api-client";
import { colors } from "@gatepass/design-tokens";

/**
 * - `unavailable`: this phone or this build of the app can't get push messages
 * - `off`: nobody has been asked, or somebody has switched them off here
 * - `blocked`: the phone's settings forbid them, and only they can change that
 */
export type Alerts = "unavailable" | "off" | "blocked" | "on";

const OFF = "gatepass.alerts-off";
const projectId: unknown = Constants.expoConfig?.extra?.eas?.projectId;
const possible =
  process.env.EXPO_OS !== "web" &&
  isDevice &&
  typeof projectId === "string" &&
  Constants.executionEnvironment !== ExecutionEnvironment.StoreClient;

/** Tells the server where this phone is reached, if its owner has allowed alerts before. */
export async function syncAlerts(session: Session): Promise<Alerts> {
  if (!possible) return "unavailable";
  const { granted, canAskAgain } = await Notifications.getPermissionsAsync();
  if (!granted) return canAskAgain ? "off" : "blocked";
  if (await SecureStore.getItemAsync(OFF)) return "off";
  await register(session);
  return "on";
}

/** Asks for permission if needed. */
export async function switchAlertsOn(session: Session): Promise<Alerts> {
  // Android asks only once there is a channel.
  await Notifications.setNotificationChannelAsync("visits", {
    name: "Visits",
    importance: AndroidImportance.HIGH,
    lightColor: colors.accent,
  });
  const { granted, canAskAgain } = await Notifications.requestPermissionsAsync();
  if (!granted) return canAskAgain ? "off" : "blocked";
  await SecureStore.deleteItemAsync(OFF);
  await register(session);
  return "on";
}

export async function switchAlertsOff(session: Session): Promise<Alerts> {
  await unwrap(session.api.DELETE("/auth/push-token"));
  await SecureStore.setItemAsync(OFF, "yes");
  return "off";
}

async function register(session: Session) {
  const { data: token } = await Notifications.getExpoPushTokenAsync({
    projectId: String(projectId),
  });
  const platform = process.env.EXPO_OS === "ios" ? "ios" : "android";
  await unwrap(session.api.PUT("/auth/push-token", { body: { token, platform } }));
}
