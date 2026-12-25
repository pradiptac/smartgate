import { router, useLocalSearchParams } from "expo-router";
import { Text } from "react-native";

import {
  Button,
  Fact,
  Note,
  Problem,
  reason,
  Row,
  Rows,
  Screen,
  Section,
  styles,
  useCan,
  VisitState,
} from "@gatepass/mobile-ui";
import {
  answerBy,
  identityStates,
  momentAt,
  stepName,
  visitorNames,
  visitTime,
} from "@gatepass/visits";

import { AnswerButtons, MovedFrom } from "@/components/answer";
import { isId } from "@/links";
import { changeable, useVisit } from "@/visits";

export default function VisitRoute() {
  const { id } = useLocalSearchParams<{ id: string }>();
  if (!isId(id)) {
    return (
      <Screen>
        <Note>This link does not name a visit.</Note>
      </Screen>
    );
  }
  return <Visit id={id} />;
}

function Visit({ id }: { id: string }) {
  const query = useVisit(id);
  const can = useCan();
  const visit = query.data;
  if (!visit) {
    return (
      <Screen>
        <Problem message={reason(query.error)} />
        {query.isPending && <Note>Loading the visit</Note>}
        {query.error && <Button label="Try again" onPress={() => void query.refetch()} />}
      </Screen>
    );
  }
  const zone = visit.location.timezone;
  const params = { id };
  return (
    <Screen refresh={() => query.refetch()}>
      <Text accessibilityRole="header" style={styles.title}>
        {visitorNames(visit)}
      </Text>
      <VisitState status={visit.status} />
      <MovedFrom visit={visit} />
      {visit.request && <Note>{`Expires if nobody answers by ${answerBy(visit)}.`}</Note>}
      {visit.request && can("booking.approve.own") && <AnswerButtons visit={visit} />}
      <Rows>
        <Fact name="Time">{visitTime(visit.scheduled_start, visit.scheduled_end, zone)}</Fact>
        <Fact name="Location">{visit.location.name}</Fact>
        <Fact name="Purpose">{visit.purpose}</Fact>
        {visit.category && <Fact name="Type of visit">{visit.category}</Fact>}
        {visit.organization && <Fact name="Organization">{visit.organization}</Fact>}
        {visit.decision?.comment && (
          <Fact name={`Message of ${visit.decision.decided_by}`}>{visit.decision.comment}</Fact>
        )}
      </Rows>
      <Section title="People">
        <Rows>
          {visit.people.map((person) => (
            <Row
              key={person.visitor_id}
              title={person.full_name}
              detail={
                person.checked_in_at
                  ? `Came in ${momentAt(person.checked_in_at, zone)}, ${
                      person.checked_out_at
                        ? `left ${momentAt(person.checked_out_at, zone)}`
                        : "still inside"
                    }`
                  : identityStates[person.identity_status]
              }
            />
          ))}
        </Rows>
      </Section>
      {changeable(visit) && (
        <>
          {can("booking.approve.own") && (
            <Button
              look="quiet"
              label="Change time"
              onPress={() => router.push({ pathname: "/visits/[id]/move", params })}
            />
          )}
          {can("booking.reject.own") && (
            <Button
              look="quiet"
              label="Cancel visit"
              onPress={() => router.push({ pathname: "/visits/[id]/cancel", params })}
            />
          )}
        </>
      )}
      <Section title="What happened">
        <Rows>
          {visit.history.map((step, i) => (
            <Row
              key={i}
              title={`${stepName(step)}${step.changed_by ? ` by ${step.changed_by}` : ""}`}
              detail={[step.reason, momentAt(step.created_at, zone)].filter(Boolean).join("\n")}
            />
          ))}
        </Rows>
      </Section>
    </Screen>
  );
}
