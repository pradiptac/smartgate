import { router } from "expo-router";
import { Text } from "react-native";

import {
  Button,
  Note,
  Problem,
  reason,
  Row,
  Rows,
  Screen,
  Section,
  styles,
  useCan,
} from "@gatepass/mobile-ui";
import { alertName, cameAt, momentAt, peopleTold } from "@gatepass/visits";

import { Face } from "@/components/face";
import { useAlerts, useRegister } from "@/register";

/** Everybody inside, for an evacuation. It always says how old it is. */
export default function Emergency() {
  const register = useRegister();
  const alerts = useAlerts();
  const can = useCan();
  const { data } = register;
  const count = data?.locations.reduce((sum, place) => sum + place.people.length, 0) ?? 0;
  const latest = alerts.data?.items[0];
  const zone = data?.locations[0]?.timezone ?? "UTC";
  return (
    <Screen refresh={() => Promise.all([register.refetch(), alerts.refetch()])}>
      {!data && <Problem message={reason(register.error)} />}
      {register.isPending && <Note>Loading</Note>}
      {data && (
        <>
          {register.isError && (
            <Problem message="This list is no longer up to date, because GatePass can’t be reached. People may have come or left since the time below." />
          )}
          <Text style={styles.body}>
            {`${count === 1 ? "1 visitor" : `${count} visitors`} inside at ${momentAt(data.generated_at, zone)}. Employees are not on this list.`}
          </Text>
          {can("emergency.alert") && (
            <Button label="Send alert" onPress={() => router.push("/send-alert")} />
          )}
          {latest && (
            <Section title="Latest alert">
              <Rows>
                <Row
                  title={`${alertName[latest.kind]}, ${latest.location_name}`}
                  detail={`${latest.message}\n${momentAt(latest.at, latest.timezone)}, sent by ${latest.sent_by} to ${peopleTold(latest)}`}
                />
              </Rows>
            </Section>
          )}
          {data.locations.map((place) => (
            <Section key={place.id} title={place.name}>
              {place.people.length === 0 ? (
                <Note>No visitor is inside.</Note>
              ) : (
                <Rows>
                  {place.people.map((person) => (
                    <Row
                      key={person.visit_id}
                      aside={<Face person={person} size={52} />}
                      title={person.full_name}
                      detail={[
                        person.organization,
                        `Visits ${[person.meeting_person, person.department].filter(Boolean).join(", ")}`,
                        `In since ${cameAt(person)}, ${person.gate_name}`,
                        person.purpose,
                        person.overdue && "Should have left",
                      ]
                        .filter(Boolean)
                        .join("\n")}
                    />
                  ))}
                </Rows>
              )}
            </Section>
          ))}
        </>
      )}
    </Screen>
  );
}
