import { Stack, type ErrorBoundaryProps } from "expo-router";
import * as SplashScreen from "expo-splash-screen";
import { StatusBar } from "expo-status-bar";
import { useEffect } from "react";

import { SessionProvider, useSession } from "@gatepass/api-client/react";
import { useWords } from "@gatepass/language/react";
import { Failed, headers, SignedIn, watchForFailures } from "@gatepass/mobile-ui";

import { about } from "@/about";
import { Desk } from "@/desk";
import { AppLanguage } from "@/language";
import { AppLock, useLock } from "@/lock";
import { session } from "@/session";

void SplashScreen.preventAutoHideAsync();
watchForFailures(about);

/** The router shows this in place of a screen that fails. */
export function ErrorBoundary({ error, retry }: ErrorBoundaryProps) {
  useEffect(() => SplashScreen.hide(), []);
  return (
    <AppLanguage>
      <Failed app="GatePass Security" error={error} retry={retry} />
    </AppLanguage>
  );
}

export default function RootLayout() {
  return (
    <SessionProvider session={session}>
      <StatusBar style="dark" />
      <AppLanguage>
        <AppLock>
          <Screens />
        </AppLock>
      </AppLanguage>
    </SessionProvider>
  );
}

function Screens() {
  const { t } = useWords();
  const { status } = useSession();
  const { locked } = useLock();
  const ready = status !== "restoring";
  const signedIn = status === "signed_in";
  useEffect(() => {
    if (ready) SplashScreen.hide();
  }, [ready]);
  if (!ready) return null;
  const stack = (
    <Stack screenOptions={headers}>
      <Stack.Protected guard={signedIn && !locked}>
        <Stack.Screen name="(tabs)" options={{ headerShown: false, title: t("Back") }} />
        <Stack.Screen
          name="decision"
          // Only a button leads away from a decision.
          options={{ headerShown: false, presentation: "fullScreenModal", gestureEnabled: false }}
        />
        <Stack.Screen name="without-scan" options={sheet(t("No code to scan"))} />
        <Stack.Screen name="choose-gate" options={sheet(t("Choose your gate"))} />
        <Stack.Screen name="exit/[visit]" options={sheet(t("Record an exit"))} />
        <Stack.Screen name="send-alert" options={sheet(t("Send an alert"))} />
      </Stack.Protected>
      <Stack.Protected guard={signedIn && locked}>
        <Stack.Screen name="locked" options={{ headerShown: false }} />
      </Stack.Protected>
      <Stack.Protected guard={!signedIn}>
        <Stack.Screen name="sign-in" options={{ headerShown: false }} />
      </Stack.Protected>
      <Stack.Screen name="+not-found" options={{ title: t("Not found") }} />
    </Stack>
  );
  if (!signedIn) return stack;
  return (
    <SignedIn>
      <Desk>{stack}</Desk>
    </SignedIn>
  );
}

const sheet = (title: string) => ({ title, presentation: "modal" as const });
