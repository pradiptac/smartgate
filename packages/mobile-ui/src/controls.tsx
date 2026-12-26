import { useRef, useState } from "react";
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
import { useWords } from "@gatepass/language/react";

/** Runs one thing at a time and remembers why the last one failed. */
export function useAction<Input extends unknown[]>(work: (...input: Input) => Promise<void>) {
  const { tell } = useWords();
  const running = useRef(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  function reset() {
    setProblem(null);
    setFields({});
  }
  async function run(...input: Input) {
    // Two taps can come before the screen shows that it is busy.
    if (running.current) return;
    running.current = true;
    setBusy(true);
    reset();
    try {
      await work(...input);
    } catch (error) {
      if (error instanceof ApiError) setFields(error.fields);
      const message =
        error instanceof ApiError ? error.message : "Something went wrong. Try again in a minute.";
      setProblem(message);
      AccessibilityInfo.announceForAccessibility(tell(message));
    } finally {
      running.current = false;
      setBusy(false);
    }
  }
  return { run: (...input: Input) => void run(...input), reset, busy, problem, fields };
}

/** What to say about a request that failed. */
export const reason = (error: Error | null) =>
  error && (error instanceof ApiError ? error.message : "Something went wrong. Try again.");

export function Problem({ message }: { message: string | null }) {
  const { tell } = useWords();
  if (!message) return null;
  return (
    <View style={styles.problem}>
      <Text selectable style={styles.body}>
        {tell(message)}
      </Text>
    </View>
  );
}

export function Field({
  label,
  hint,
  problem: found,
  ...props
}: TextInputProps & { label: string; hint?: string; problem?: string }) {
  const { tell } = useWords();
  const problem = found && tell(found);
  return (
    <View>
      <Text style={styles.label}>{label}</Text>
      {hint && <Text style={styles.hint}>{hint}</Text>}
      <TextInput
        accessibilityLabel={label}
        accessibilityHint={problem ?? hint}
        autoCapitalize="none"
        autoCorrect={false}
        {...props}
        style={[styles.input, props.multiline && styles.lines, problem && styles.wrong]}
      />
      {problem && <Text style={styles.fault}>{problem}</Text>}
    </View>
  );
}

export function Button({
  label,
  hint,
  onPress,
  busy = false,
  look = "primary",
}: {
  label: string;
  /** What a screen reader adds where the label alone is not enough. */
  hint?: string;
  onPress: () => void;
  busy?: boolean;
  look?: "primary" | "quiet";
}) {
  const primary = look === "primary";
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityHint={hint}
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
    borderCurve: "continuous",
    paddingHorizontal: 12,
    fontSize: 17,
    color: colors.ink,
    backgroundColor: colors.card,
  },
  lines: { minHeight: 90, paddingVertical: 12, textAlignVertical: "top" },
  wrong: { borderColor: colors.danger, borderWidth: 2 },
  fault: { marginTop: 4, fontSize: 15, color: colors.danger },
  button: {
    minHeight: 50,
    borderRadius: 10,
    borderCurve: "continuous",
    alignItems: "center",
    justifyContent: "center",
    paddingHorizontal: 20,
    paddingVertical: 10,
  },
  buttonText: { fontSize: 17, fontWeight: "600", color: colors.ink, textAlign: "center" },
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
