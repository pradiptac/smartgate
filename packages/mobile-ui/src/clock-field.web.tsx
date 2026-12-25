import { Text, View } from "react-native";

import type { ClockFieldProps } from "./clock-field";
import { styles as shared } from "./controls";

/** Browsers have their own pickers. The tests use this one. */
export function ClockField({ label, mode, value, onChange, min, problem }: ClockFieldProps) {
  return (
    <View>
      <Text style={shared.label}>{label}</Text>
      <input
        aria-label={label}
        type={mode}
        min={min}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        style={{ minHeight: 50, fontSize: 17, marginTop: 6 }}
      />
      {problem && <Text style={shared.fault}>{problem}</Text>}
    </View>
  );
}
