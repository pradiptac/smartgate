import { StyleSheet, Text, View } from "react-native";

import type { Schemas } from "@gatepass/api-client";
import { colors } from "@gatepass/design-tokens";
import { timeAt, visitorNames, visitStates } from "@gatepass/visits";

import { Row, StateLabel, type Tone } from "./list";

type Booking = Schemas["Booking"];

const tones: Record<Schemas["BookingStatus"], Tone> = {
  pending_approval: "waiting",
  approved: "good",
  completed: "good",
  rejected: "bad",
  cancelled: "quiet",
  expired: "quiet",
  no_show: "quiet",
};

export const VisitState = ({ status }: { status: Schemas["BookingStatus"] }) => (
  <StateLabel tone={tones[status]}>{visitStates[status]}</StateLabel>
);

/** Times in front of a row, as in the register at a gate. */
export function Times({ from, until }: { from: string; until?: string }) {
  return (
    <View style={styles.times}>
      <Text style={styles.from}>{from}</Text>
      {until && <Text style={styles.until}>{until}</Text>}
    </View>
  );
}

/** A visit in a list whose heading names the day. */
export function VisitRow({ visit, onPress }: { visit: Booking; onPress: () => void }) {
  const zone = visit.location.timezone;
  return (
    <Row
      aside={
        <Times
          from={timeAt(visit.scheduled_start, zone)}
          until={timeAt(visit.scheduled_end, zone)}
        />
      }
      title={visitorNames(visit)}
      detail={[visit.organization, visit.purpose].filter(Boolean).join(", ")}
      onPress={onPress}
    >
      {visit.status !== "approved" && <VisitState status={visit.status} />}
    </Row>
  );
}

const styles = StyleSheet.create({
  times: { minWidth: 62 },
  from: { fontSize: 17, fontWeight: "700", color: colors.ink, fontVariant: ["tabular-nums"] },
  until: { fontSize: 15, color: colors.muted, fontVariant: ["tabular-nums"] },
});
