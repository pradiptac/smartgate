import DateTimePicker from "@expo/ui/community/datetime-picker";
import { useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";

import { colors } from "@gatepass/design-tokens";

import { styles as shared } from "./controls";

export interface ClockFieldProps {
  label: string;
  mode: "date" | "time";
  /** 2027-01-31 or 09:30, or empty. */
  value: string;
  onChange: (value: string) => void;
  /** Where the picker opens as long as nothing is chosen. */
  start: string;
  /** The earliest day. */
  min?: string;
  problem?: string;
}

const two = (n: number) => String(n).padStart(2, "0");

/*
 * The pickers work in the time zone of the phone. A visit has the time of its location, so
 * a Date only carries the numbers that somebody reads and chooses, and is never a moment.
 */
function toDate(mode: "date" | "time", value: string) {
  if (mode === "time") {
    const [hour = 9, minute = 0] = value.split(":").map(Number);
    return new Date(2027, 0, 1, hour, minute);
  }
  const [year = 2027, month = 1, day = 1] = value.split("-").map(Number);
  return new Date(year, month - 1, day, 12);
}

const fromDate = (mode: "date" | "time", date: Date) =>
  mode === "time"
    ? `${two(date.getHours())}:${two(date.getMinutes())}`
    : `${date.getFullYear()}-${two(date.getMonth() + 1)}-${two(date.getDate())}`;

const shown = (mode: "date" | "time", value: string) =>
  mode === "time"
    ? toDate(mode, value).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })
    : toDate(mode, value).toLocaleDateString(undefined, {
        weekday: "short",
        day: "numeric",
        month: "short",
      });

/** A day or a time, chosen with the picker of the phone. */
export function ClockField({ label, mode, value, onChange, start, min, problem }: ClockFieldProps) {
  const [open, setOpen] = useState(false);
  const android = process.env.EXPO_OS === "android";
  return (
    <View>
      <Text style={shared.label}>{label}</Text>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={label}
        accessibilityValue={{ text: value ? shown(mode, value) : "Not chosen" }}
        accessibilityHint={problem}
        accessibilityState={{ expanded: open }}
        onPress={() => {
          if (!value && !android) onChange(start);
          setOpen(android || !open);
        }}
        style={[shared.input, styles.field, problem ? shared.wrong : null]}
      >
        <Text style={[shared.body, !value && styles.empty]}>
          {value ? shown(mode, value) : "Choose"}
        </Text>
      </Pressable>
      {open && (
        <DateTimePicker
          mode={mode}
          value={toDate(mode, value || start)}
          minimumDate={min ? toDate("date", min) : undefined}
          display={android ? "default" : mode === "date" ? "inline" : "spinner"}
          accentColor={colors.accent}
          onValueChange={(_, date) => {
            if (android) setOpen(false);
            onChange(fromDate(mode, date));
          }}
          onDismiss={() => setOpen(false)}
        />
      )}
      {problem && <Text style={shared.fault}>{problem}</Text>}
    </View>
  );
}

const styles = StyleSheet.create({
  field: { justifyContent: "center" },
  empty: { color: colors.muted },
});
