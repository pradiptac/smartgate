import { randomUUID } from "expo-crypto";
import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Text } from "react-native";

import { ApiError, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import type { Text as Says } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";
import {
  Button,
  Choice,
  Field,
  Note,
  Notice,
  Problem,
  reason,
  Row,
  Rows,
  Screen,
  styles,
  useAction,
} from "@gatepass/mobile-ui";
import { allows, cameAt } from "@gatepass/visits";

import { Face } from "@/components/face";
import { useInside, useInsideChanged, useStations } from "@/gate";

/** Records that somebody has left who was not scanned on the way out. */
export default function Exit() {
  const words = useWords();
  const { t } = words;
  const { visit } = useLocalSearchParams<{ visit: string }>();
  const { session } = useSession();
  const inside = useInside();
  const stations = useStations();
  const changed = useInsideChanged();
  const [key] = useState(randomUUID);
  const [chosen, setChosen] = useState<string>();
  const [why, setWhy] = useState("");
  const person = inside.data?.items.find(({ visit_id }) => visit_id === visit);
  const gates = (stations.data?.items ?? []).filter(
    (gate) => gate.location_id === person?.location_id && allows(gate, "exit"),
  );
  const gate = gates.find(({ id }) => id === chosen) ?? gates[0];
  const form = useAction(async () => {
    if (!why.trim()) {
      throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", {
        reason: "Say how you know." satisfies Says,
      });
    }
    await unwrap(
      session.api.POST("/gate/manual-exception", {
        params: { header: { "Idempotency-Key": key } },
        body: { gate_id: gate!.id, direction: "exit", visit_id: visit, reason: why.trim() },
      }),
    );
    router.back();
    void changed();
  });
  if (!person) {
    return (
      <Screen>
        <Problem message={reason(inside.error)} />
        {inside.isPending && <Note>{t("Loading")}</Note>}
        {inside.isSuccess && <Notice>{t("This person is no longer inside.")}</Notice>}
      </Screen>
    );
  }
  return (
    <Screen>
      <Rows>
        <Row
          aside={<Face person={person} size={52} />}
          title={person.full_name}
          detail={t("In since {time}, {place}", {
            time: cameAt(person, words),
            place: person.location_name,
          })}
        />
      </Rows>
      <Text style={styles.body}>
        {t(
          "Do this only if you know that they are out of the building. The emergency register will no longer list them.",
        )}
      </Text>
      {gates.length > 1 && (
        <Choice
          label={t("Gate")}
          options={gates.map(({ id, name }) => ({ value: id, label: name }))}
          value={gate?.id}
          onChange={setChosen}
        />
      )}
      {stations.isSuccess && !gate && <Notice>{t("You have no gate at this location.")}</Notice>}
      <Field
        label={t("How do you know, and why was there no scan?")}
        hint={t("It is kept with your name.")}
        autoCapitalize="sentences"
        autoCorrect
        multiline
        maxLength={300}
        value={why}
        onChangeText={setWhy}
        problem={form.fields.reason}
      />
      <Problem message={form.problem} />
      {gate && <Button label={t("Record exit")} busy={form.busy} onPress={form.run} />}
    </Screen>
  );
}
