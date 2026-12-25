import { useCallback, useEffect, useState } from "react";
import { ScrollView, StyleSheet, Text } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { colors } from "@gatepass/design-tokens";

import { Button, Problem, styles as shared, useAction } from "./controls";

/** Who is signed in. The home screen until the apps have their own. */
export function AccountScreen() {
  const { session } = useSession();
  const [me, setMe] = useState<Schemas["Me"]>();
  const [problem, setProblem] = useState<string | null>(null);
  const signOut = useAction(() => session.signOut());

  const load = useCallback(() => {
    unwrap(session.api.GET("/auth/me")).then(
      (loaded) => {
        setMe(loaded);
        setProblem(null);
      },
      (error: unknown) => setProblem(error instanceof ApiError ? error.message : String(error)),
    );
  }, [session]);
  useEffect(load, [load]);

  return (
    <SafeAreaView style={styles.screen}>
      <ScrollView contentContainerStyle={styles.content}>
        {me && (
          <>
            <Text style={shared.hint}>{me.tenant.name}</Text>
            <Text accessibilityRole="header" style={shared.title}>
              {me.display_name}
            </Text>
            <Text style={shared.body}>
              {me.roles.map((role) => role.name).join(", ") || "No role yet. Ask an administrator."}
            </Text>
          </>
        )}
        {!me && !problem && <Text style={shared.hint}>Loading your account</Text>}
        <Problem message={problem} />
        {problem && <Button label="Try again" onPress={load} />}
        <Button label="Sign out" look="quiet" busy={signOut.busy} onPress={signOut.run} />
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.concrete },
  content: { padding: 20, gap: 14 },
});
