import type { ReactNode } from "react";
import { KeyboardAvoidingView, Platform, ScrollView, StyleSheet, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";

import { colors } from "@gatepass/design-tokens";

import { styles as shared } from "./controls";

/** A pass on its lanyard: the frame around every signed-out screen. */
export function PassScreen({
  issuer,
  title,
  children,
}: {
  issuer: string;
  title: string;
  children: ReactNode;
}) {
  return (
    <SafeAreaView style={styles.screen}>
      <KeyboardAvoidingView
        style={styles.screen}
        behavior={Platform.OS === "ios" ? "padding" : undefined}
      >
        <ScrollView contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
          <View style={styles.strap} />
          <View style={styles.clip} />
          <View style={styles.card}>
            <View style={styles.slot} />
            <View>
              <Text style={shared.hint}>{issuer}</Text>
              <Text accessibilityRole="header" style={shared.title}>
                {title}
              </Text>
            </View>
            {children}
          </View>
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.concrete },
  content: { padding: 16, paddingTop: 0, maxWidth: 480, width: "100%", alignSelf: "center" },
  strap: { width: 36, height: 56, backgroundColor: colors.strap, alignSelf: "center" },
  clip: {
    width: 44,
    height: 34,
    marginTop: -10,
    marginBottom: -26,
    zIndex: 1,
    borderRadius: 6,
    backgroundColor: colors.ink,
    alignSelf: "center",
  },
  card: {
    gap: 18,
    padding: 22,
    paddingTop: 18,
    borderRadius: 18,
    borderWidth: 1,
    borderColor: colors.line,
    backgroundColor: colors.card,
  },
  slot: {
    width: 72,
    height: 11,
    borderRadius: 6,
    borderWidth: 1,
    borderColor: colors.line,
    backgroundColor: colors.concrete,
    alignSelf: "center",
  },
});
