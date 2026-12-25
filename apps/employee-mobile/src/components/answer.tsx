import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { StyleSheet, Text, View } from "react-native";

import { ApiError } from "@gatepass/api-client";
import {
  Button,
  Field,
  Note,
  Notice,
  Problem,
  reason,
  Screen,
  styles as shared,
  useAction,
} from "@gatepass/mobile-ui";
import { visitorNames, visitTime } from "@gatepass/visits";

import { useVisit, useVisitsChanged, type Booking } from "@/visits";

/** Approve and decline, each with a question before it. */
export function AnswerButtons({ visit }: { visit: Booking }) {
  const params = { id: visit.id };
  const names = visitorNames(visit);
  return (
    <View style={styles.pair}>
      <View style={styles.half}>
        <Button
          label="Approve"
          hint={`The visit of ${names}`}
          onPress={() => router.push({ pathname: "/visits/[id]/approve", params })}
        />
      </View>
      <View style={styles.half}>
        <Button
          label="Decline"
          hint={`The visit of ${names}`}
          look="quiet"
          onPress={() => router.push({ pathname: "/visits/[id]/decline", params })}
        />
      </View>
    </View>
  );
}

/** What a request asks for, if the visit had another time before. */
export function MovedFrom({ visit }: { visit: Booking }) {
  const moved = visit.request?.moved;
  if (!moved) return null;
  const who = moved.by === "visitor" ? "The visitor" : "Reception";
  const when = visitTime(moved.from_start, moved.from_end, visit.location.timezone);
  return (
    <Notice>{`${who} asks to move it from ${when}${moved.reason ? `: ${moved.reason}` : ""}`}</Notice>
  );
}

/** Asks for a remark about a visit and then does what the button says. */
export function RemarkScreen({
  label,
  hint,
  action,
  required,
  possible,
  send,
}: {
  label: string;
  hint: string;
  action: string;
  required: boolean;
  /** Whether the visit is still in a state for this. */
  possible: (visit: Booking) => boolean;
  send: (visit: Booking, text: string) => Promise<unknown>;
}) {
  const { id } = useLocalSearchParams<{ id: string }>();
  const query = useVisit(id);
  const changed = useVisitsChanged();
  const [text, setText] = useState("");
  const visit = query.data;
  const form = useAction(async () => {
    const remark = text.trim();
    if (required && !remark) {
      throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", {
        reason: "Give a reason. The visitor sees it.",
      });
    }
    await send(visit!, remark);
    await changed();
    router.back();
  });
  // Once it is done, the visit has changed, and this screen is about to close.
  const over = visit && !possible(visit) && !form.busy;
  return (
    <Screen>
      <Problem message={reason(query.error) ?? form.problem} />
      {query.isPending && <Note>Loading the visit</Note>}
      {visit && (
        <View style={styles.what}>
          <Text style={shared.label}>{visitorNames(visit)}</Text>
          <Text style={shared.body}>
            {visitTime(visit.scheduled_start, visit.scheduled_end, visit.location.timezone)}
          </Text>
          <Text style={shared.hint}>{visit.location.name}</Text>
        </View>
      )}
      {over && <Notice>This is no longer possible. Somebody has changed the visit.</Notice>}
      {visit && !over && (
        <>
          <Field
            label={label}
            hint={hint}
            value={text}
            onChangeText={setText}
            multiline
            autoCapitalize="sentences"
            autoCorrect
            maxLength={300}
            problem={form.fields.comment ?? form.fields.reason}
          />
          <Button label={action} busy={form.busy} onPress={form.run} />
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  pair: { flexDirection: "row", gap: 12 },
  half: { flex: 1 },
  what: { gap: 2 },
});
