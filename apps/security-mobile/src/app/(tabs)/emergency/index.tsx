import { router } from "expo-router";
import { Text } from "react-native";

import { useWords } from "@gatepass/language/react";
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
  const words = useWords();
  const { t } = words;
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
      {register.isPending && <Note>{t("Loading")}</Note>}
      {data && (
        <>
          {register.isError && (
            <Problem
              message={t(
                "This list is no longer up to date, because GatePass can’t be reached. People may have come or left since the time below.",
              )}
            />
          )}
          <Text style={styles.body}>
            {t("{visitors} inside at {time}. Employees are not on this list.", {
              visitors: count === 1 ? t("1 visitor") : t("{number} visitors", { number: count }),
              time: momentAt(data.generated_at, zone, words),
            })}
          </Text>
          {can("emergency.alert") && (
            <Button label={t("Send alert")} onPress={() => router.push("/send-alert")} />
          )}
          {latest && (
            <Section title={t("Latest alert")}>
              <Rows>
                <Row
                  title={`${t(alertName[latest.kind])}, ${latest.location_name}`}
                  detail={`${latest.message}\n${t("{time}, sent by {name} to {people}", {
                    time: momentAt(latest.at, latest.timezone, words),
                    name: latest.sent_by,
                    people: peopleTold(latest, words),
                  })}`}
                />
              </Rows>
            </Section>
          )}
          {data.locations.map((place) => (
            <Section key={place.id} title={place.name}>
              {place.people.length === 0 ? (
                <Note>{t("No visitor is inside.")}</Note>
              ) : (
                <Rows>
                  {place.people.map((person) => (
                    <Row
                      key={person.visit_id}
                      aside={<Face person={person} size={52} />}
                      title={person.full_name}
                      detail={[
                        person.organization,
                        t("Visits {name}", {
                          name: [person.meeting_person, person.department]
                            .filter(Boolean)
                            .join(", "),
                        }),
                        t("In since {time}, {place}", {
                          time: cameAt(person, words),
                          place: person.gate_name,
                        }),
                        person.purpose,
                        person.overdue && t("Should have left"),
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
