import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Field,
  Note,
  Notice,
  Problem,
  reason,
  Screen,
  TimeFields,
  useAction,
} from "@gatepass/mobile-ui";
import { fromInstant, readTimes, visitorNames } from "@gatepass/visits";

import { changeable, useVisit, useVisitsChanged } from "@/visits";

export default function Move() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const query = useVisit(id);
  return (
    <Screen>
      <Problem message={reason(query.error)} />
      {query.isPending && <Note>Loading the visit</Note>}
      {query.data && <MoveForm visit={query.data} />}
    </Screen>
  );
}

function MoveForm({ visit }: { visit: Schemas["BookingDetail"] }) {
  const { session } = useSession();
  const changed = useVisitsChanged();
  const zone = visit.location.timezone;
  const from = fromInstant(visit.scheduled_start, zone);
  const until = fromInstant(visit.scheduled_end, zone);
  const [times, setTimes] = useState({ day: from.day, from: from.time, until: until.time });
  const [remark, setRemark] = useState("");
  const form = useAction(async () => {
    await unwrap(
      session.api.POST("/employee/bookings/{id}/reschedule", {
        params: { path: { id: visit.id } },
        body: { ...readTimes(times, zone), reason: remark.trim() || null },
      }),
    );
    await changed();
    router.back();
  });
  if (!changeable(visit) && !form.busy) {
    return <Notice>This visit can no longer move.</Notice>;
  }
  return (
    <>
      <Note>{`${visitorNames(visit)}, ${visit.location.name}. The new time counts as approved by you, and the visitor gets a message.`}</Note>
      <Problem message={form.problem} />
      <TimeFields value={times} onChange={setTimes} zone={zone} problems={form.fields} />
      <Field
        label="Reason (optional)"
        value={remark}
        onChangeText={setRemark}
        autoCapitalize="sentences"
        autoCorrect
        maxLength={300}
        problem={form.fields.reason}
      />
      <Button label="Move visit" busy={form.busy} onPress={form.run} />
    </>
  );
}
