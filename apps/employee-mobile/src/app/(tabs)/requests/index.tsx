import { View } from "react-native";

import {
  Button,
  Fact,
  Note,
  Problem,
  reason,
  Rows,
  Screen,
  Section,
  useCan,
} from "@gatepass/mobile-ui";
import { answerBy, visitorNames, visitTime } from "@gatepass/visits";

import { AnswerButtons, MovedFrom } from "@/components/answer";
import { usePending, useVisitsChanged } from "@/visits";

export default function Requests() {
  const pending = usePending();
  const reload = useVisitsChanged();
  const can = useCan();
  return (
    <Screen refresh={reload}>
      <Problem message={reason(pending.error)} />
      {pending.isPending && <Note>Loading requests</Note>}
      {pending.isSuccess && pending.visits.length === 0 && (
        <Note>No requests. We tell you when somebody asks to visit you.</Note>
      )}
      {pending.visits.map((visit) => (
        <Section key={visit.id} title={visitorNames(visit)} note={visit.organization ?? undefined}>
          <MovedFrom visit={visit} />
          <Rows>
            <Fact name="Time">
              {visitTime(visit.scheduled_start, visit.scheduled_end, visit.location.timezone)}
            </Fact>
            <Fact name="Location">{visit.location.name}</Fact>
            <Fact name="Purpose">{visit.purpose}</Fact>
            {visit.people.length > 1 && (
              <Fact name="People">{visit.people.map((p) => p.full_name).join(", ")}</Fact>
            )}
          </Rows>
          <Note>{`Expires if nobody answers by ${answerBy(visit)}.`}</Note>
          {can("booking.approve.own") && <AnswerButtons visit={visit} />}
        </Section>
      ))}
      {pending.hasNextPage && (
        <View>
          <Button
            look="quiet"
            label="Show more"
            busy={pending.isFetchingNextPage}
            onPress={() => void pending.fetchNextPage()}
          />
        </View>
      )}
    </Screen>
  );
}
