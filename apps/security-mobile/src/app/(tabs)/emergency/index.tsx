import { useQuery } from "@tanstack/react-query";
import { Text } from "react-native";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Note, Problem, reason, Row, Rows, Screen, Section, styles } from "@gatepass/mobile-ui";
import { cameAt, momentAt } from "@gatepass/visits";

import { Face } from "@/components/face";

/** Everybody inside, for an evacuation. It always says how old it is. */
export default function Emergency() {
  const { session } = useSession();
  const register = useQuery({
    queryKey: ["register"],
    queryFn: () => unwrap(session.api.GET("/gate/emergency-register")),
    refetchInterval: 15_000,
    // Without a connection it has to fail and say so, and not wait silently.
    networkMode: "always",
  });
  const { data } = register;
  const count = data?.locations.reduce((sum, place) => sum + place.people.length, 0) ?? 0;
  const zone = data?.locations[0]?.timezone ?? "UTC";
  return (
    <Screen refresh={() => register.refetch()}>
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
