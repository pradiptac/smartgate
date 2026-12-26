import { Stack, type ErrorBoundaryProps } from "expo-router";
import * as SplashScreen from "expo-splash-screen";
import { StatusBar } from "expo-status-bar";
import { useEffect } from "react";

import { SessionProvider, useSession } from "@gatepass/api-client/react";
import { Failed, headers, SignedIn, watchForFailures } from "@gatepass/mobile-ui";

import { about } from "@/about";
import { OpenFromAlert } from "@/components/open-from-alert";
import { openVisit, useWaitingLink } from "@/links";
import { session } from "@/session";

void SplashScreen.preventAutoHideAsync();
watchForFailures(about);

/** The router shows this in place of a screen that fails. */
export function ErrorBoundary({ error, retry }: ErrorBoundaryProps) {
  useEffect(() => SplashScreen.hide(), []);
  return <Failed app="GatePass" error={error} retry={retry} />;
}

export default function RootLayout() {
  return (
    <SessionProvider session={session}>
      <StatusBar style="dark" />
      <Screens />
    </SessionProvider>
  );
}

function Screens() {
  const { status } = useSession();
  const ready = status !== "restoring";
  const signedIn = status === "signed_in";
  useEffect(() => {
    if (ready) SplashScreen.hide();
  }, [ready]);
  const waiting = useWaitingLink(status);
  if (!ready) return null;
  const stack = (
    <Stack screenOptions={headers}>
      <Stack.Protected guard={signedIn}>
        <Stack.Screen name="(tabs)" options={{ headerShown: false, title: "Back" }} />
        <Stack.Screen name="visits/[id]/index" options={{ title: "Visit" }} />
        <Stack.Screen name="visits/[id]/approve" options={sheet("Approve this visit?")} />
        <Stack.Screen name="visits/[id]/decline" options={sheet("Decline this visit?")} />
        <Stack.Screen name="visits/[id]/move" options={sheet("Change the time")} />
        <Stack.Screen name="visits/[id]/cancel" options={sheet("Cancel this visit?")} />
        <Stack.Screen name="invite" options={sheet("Invite a visitor")} />
      </Stack.Protected>
      <Stack.Protected guard={!signedIn}>
        <Stack.Screen name="sign-in" options={{ headerShown: false }} />
      </Stack.Protected>
      <Stack.Screen name="+not-found" options={{ title: "Not found" }} />
    </Stack>
  );
  if (!signedIn) return stack;
  return (
    <SignedIn>
      {stack}
      <OpenFromAlert />
      {waiting && <OpenVisit id={waiting} />}
    </SignedIn>
  );
}

function OpenVisit({ id }: { id: string }) {
  useEffect(() => openVisit(id), [id]);
  return null;
}

const sheet = (title: string) => ({ title, presentation: "modal" as const });
