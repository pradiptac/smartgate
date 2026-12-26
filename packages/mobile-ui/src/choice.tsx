import { Pressable, StyleSheet, Text, View } from "react-native";

import { colors } from "@gatepass/design-tokens";
import { useWords } from "@gatepass/language/react";

import { styles as shared } from "./controls";

/** Picks one of a few options, all of which show. */
export function Choice<Value extends string>({
  label,
  hideLabel = false,
  options,
  value,
  onChange,
  problem,
}: {
  label: string;
  hideLabel?: boolean;
  options: { value: Value; label: string }[];
  value: Value | undefined;
  onChange: (value: Value) => void;
  problem?: string;
}) {
  const { tell } = useWords();
  return (
    <View style={styles.group}>
      {!hideLabel && <Text style={shared.label}>{label}</Text>}
      <View accessibilityRole="radiogroup" accessibilityLabel={label} style={styles.options}>
        {options.map((option) => {
          const checked = option.value === value;
          return (
            <Pressable
              key={option.value}
              accessibilityRole="radio"
              accessibilityState={{ checked }}
              aria-checked={checked}
              onPress={() => onChange(option.value)}
              style={[styles.option, checked && styles.checked]}
            >
              <Text style={[styles.text, checked && styles.checkedText]}>{option.label}</Text>
            </Pressable>
          );
        })}
      </View>
      {problem && <Text style={shared.fault}>{tell(problem)}</Text>}
    </View>
  );
}

const styles = StyleSheet.create({
  group: { gap: 6 },
  options: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  option: {
    minHeight: 46,
    justifyContent: "center",
    paddingHorizontal: 14,
    paddingVertical: 8,
    borderWidth: 1,
    borderColor: colors.muted,
    borderRadius: 10,
    borderCurve: "continuous",
    backgroundColor: colors.card,
  },
  checked: { borderColor: colors.green, backgroundColor: colors.green },
  text: { fontSize: 17, color: colors.ink },
  checkedText: { color: colors.card, fontWeight: "600" },
});
