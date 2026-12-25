import { Text, View, StyleSheet } from "react-native";

import { sameClock, todayAt } from "@gatepass/visits";

import { ClockField } from "./clock-field";
import { styles as shared } from "./controls";

export interface VisitTimes {
  day: string;
  from: string;
  until: string;
}

/** One day and two times, as clocks show them at the location. */
export function TimeFields({
  value,
  onChange,
  zone,
  problems,
}: {
  value: VisitTimes;
  onChange: (value: VisitTimes) => void;
  /** Known only after a location was chosen. */
  zone?: string;
  problems: Record<string, string>;
}) {
  const today = todayAt(zone ?? "UTC");
  const elsewhere = zone && !sameClock(zone, Intl.DateTimeFormat().resolvedOptions().timeZone);
  const set = (key: keyof VisitTimes) => (text: string) => onChange({ ...value, [key]: text });
  return (
    <View style={styles.fields}>
      <ClockField
        label="Day"
        mode="date"
        value={value.day}
        onChange={set("day")}
        start={today}
        min={today}
        problem={problems.scheduled_start}
      />
      <ClockField
        label="From"
        mode="time"
        value={value.from}
        onChange={set("from")}
        start="10:00"
      />
      <ClockField
        label="Until"
        mode="time"
        value={value.until}
        onChange={set("until")}
        start={value.from || "11:00"}
        problem={problems.scheduled_end}
      />
      {elsewhere && (
        <Text style={shared.hint}>
          These are times at the location ({zone.replaceAll("_", " ")}), not where you are.
        </Text>
      )}
    </View>
  );
}

const styles = StyleSheet.create({ fields: { gap: 18 } });
