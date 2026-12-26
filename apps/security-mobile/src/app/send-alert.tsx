import { useQueryClient } from "@tanstack/react-query";
import { randomUUID } from "expo-crypto";
import { router } from "expo-router";
import { useState } from "react";
import { Text } from "react-native";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Choice,
  Field,
  Note,
  Notice,
  Problem,
  reason,
  Screen,
  styles,
  useAction,
} from "@gatepass/mobile-ui";
import { alertName, alertUsuals } from "@gatepass/visits";

import { useRegister } from "@/register";

type Kind = Schemas["AlertKind"];

/** Tells everybody at a location what to do. */
export default function SendAlert() {
  const { session } = useSession();
  const queries = useQueryClient();
  const register = useRegister();
  // Whoever is in a hurry presses twice. The server sends one key once.
  const [key] = useState(randomUUID);
  const [chosen, setChosen] = useState<string>();
  const [kind, setKind] = useState<Kind>("emergency");
  const [message, setMessage] = useState(alertUsuals.emergency);
  const places = register.data?.locations ?? [];
  // With several locations, somebody has to say which one is meant.
  const place = places.length === 1 ? places[0]!.id : chosen;
  const form = useAction(async () => {
    await unwrap(
      session.api.POST("/gate/emergency-alerts", {
        params: { header: { "Idempotency-Key": key } },
        body: { location_id: place!, kind, message: message.trim() },
      }),
    );
    router.back();
    void queries.invalidateQueries({ queryKey: ["alerts"] });
  });
  return (
    <Screen>
      <Text style={styles.body}>
        Everybody who works at the location, everybody with a visitor there and the visitors inside
        get it in the app, by email and by text message. It does not call the fire brigade or the
        police.
      </Text>
      <Choice
        label="What it is"
        options={[
          { value: "emergency", label: alertName.emergency },
          { value: "all_clear", label: alertName.all_clear },
        ]}
        value={kind}
        onChange={(next: Kind) => {
          if (message === alertUsuals[kind]) setMessage(alertUsuals[next]);
          setKind(next);
        }}
      />
      {!register.data && <Problem message={reason(register.error)} />}
      {register.isPending && <Note>Loading locations</Note>}
      {places.length > 1 && (
        <Choice
          label="Location"
          options={places.map(({ id, name }) => ({ value: id, label: name }))}
          value={place}
          onChange={setChosen}
        />
      )}
      <Field
        label="What to do"
        hint="It shows on locked phones, so name no visitor."
        autoCapitalize="sentences"
        autoCorrect
        multiline
        maxLength={300}
        value={message}
        onChangeText={setMessage}
        problem={form.fields.message}
      />
      <Problem message={form.problem} />
      {place ? (
        <Button label="Send alert" busy={form.busy} onPress={form.run} />
      ) : (
        places.length > 1 && <Notice>Choose the location first.</Notice>
      )}
    </Screen>
  );
}
