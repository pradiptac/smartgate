import { useState } from "react";
import {
  AccessibilityInfo,
  Pressable,
  StyleSheet,
  Text,
  TextInput,
  View,
  type TextInputProps,
} from "react-native";

import { ApiError } from "@gatepass/api-client";
import { colors } from "@gatepass/design-tokens";

/** Runs one thing at a time and remembers why the last one failed. */
export function useAction(work: () => Promise<void>) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  async function run() {
    if (busy) return;
    setBusy(true);
    setProblem(null);
    try {
      await work();
    } catch (error) {
      const message =
        error instanceof ApiError ? error.message : "Something went wrong. Try again in a minute.";
      setProblem(message);
      AccessibilityInfo.announceForAccessibility(message);
    } finally {
      setBusy(false);
    }
  }
  return { run: () => void run(), busy, problem };
}

export function Problem({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <View style={styles.problem}>
      <Text style={styles.body}>{message}</Text>
    </View>
  );
}

export function Field({
  label,
  hint,
  ...props
}: TextInputProps & { label: string; hint?: string }) {
  return (
    <View>
      <Text style={styles.label}>{label}</Text>
      {hint && <Text style={styles.hint}>{hint}</Text>}
      <TextInput
        accessibilityLabel={label}
        accessibilityHint={hint}
        autoCapitalize="none"
        autoCorrect={false}
        {...props}
        style={styles.input}
      />
    </View>
  );
}

export function Button({
  label,
  onPress,
  busy = false,
  look = "primary",
}: {
  label: string;
  onPress: () => void;
  busy?: boolean;
  look?: "primary" | "quiet";
}) {
  const primary = look === "primary";
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ busy, disabled: busy }}
      disabled={busy}
      onPress={onPress}
      style={({ pressed }) => [
        styles.button,
        primary ? styles.primary : styles.quiet,
        pressed && (primary ? styles.primaryPressed : styles.quietPressed),
        busy && styles.busy,
      ]}
    >
      <Text style={[styles.buttonText, primary && styles.primaryText]}>{label}</Text>
    </Pressable>
  );
}

export const styles = StyleSheet.create({
  title: { fontSize: 30, fontWeight: "700", color: colors.ink },
  body: { fontSize: 17, lineHeight: 24, color: colors.ink },
  label: { fontSize: 17, fontWeight: "600", color: colors.ink },
  hint: { fontSize: 15, color: colors.muted },
  input: {
    marginTop: 6,
    minHeight: 50,
    borderWidth: 1,
    borderColor: colors.muted,
    borderRadius: 10,
    paddingHorizontal: 12,
    fontSize: 17,
    color: colors.ink,
    backgroundColor: colors.card,
  },
  button: {
    minHeight: 50,
    borderRadius: 10,
    alignItems: "center",
    justifyContent: "center",
    paddingHorizontal: 20,
  },
  buttonText: { fontSize: 17, fontWeight: "600", color: colors.ink },
  primary: { backgroundColor: colors.green },
  primaryPressed: { backgroundColor: colors.greenDark },
  primaryText: { color: colors.card },
  quiet: { borderWidth: 1, borderColor: colors.line, backgroundColor: colors.card },
  quietPressed: { backgroundColor: colors.concrete },
  busy: { opacity: 0.6 },
  problem: {
    borderLeftWidth: 4,
    borderLeftColor: colors.danger,
    borderRadius: 8,
    backgroundColor: colors.dangerSoft,
    padding: 14,
  },
});
