import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Text } from "react-native";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import type { Text as Says } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";
import {
  Button,
  Choice,
  Field,
  Problem,
  secureDeviceStore,
  Section,
  styles,
  useAction,
} from "@gatepass/mobile-ui";

type Stations = {
  device_status: "pending" | "active" | "revoked" | null;
  items: Schemas["Station"][];
};

/** Passes are scanned only with devices that a supervisor has approved for the gate. */
export function GateNotReady({ stations }: { stations: Stations }) {
  const { t } = useWords();
  if (stations.items.length === 0) {
    return (
      <Section title={t("No gate is assigned to you")}>
        <Text style={styles.body}>
          {t("Ask an administrator to give you a gate, and check that the gate is in use.")}
        </Text>
      </Section>
    );
  }
  if (stations.device_status === "pending") {
    return (
      <Section title={t("Waiting for approval")}>
        <Text style={styles.body}>
          {t(
            "A supervisor has to approve this phone for a gate, in GatePass reception under Gate, Devices. This screen goes on by itself when they have.",
          )}
        </Text>
      </Section>
    );
  }
  if (stations.device_status === "active") {
    return (
      <Section title={t("This phone may not scan at your gate")}>
        <Text style={styles.body}>
          {t("A supervisor can approve it for the gate where you work.")}
        </Text>
      </Section>
    );
  }
  return (
    <Section title={t("Register this phone")}>
      <Text style={styles.body}>
        {t(
          "Passes are scanned only on devices that a supervisor has approved. You do this once for each phone, and everybody who works with it can use it.",
        )}
      </Text>
      <Register stations={stations.items} />
    </Section>
  );
}

function Register({ stations }: { stations: Schemas["Station"][] }) {
  const { t } = useWords();
  const { session } = useSession();
  const queries = useQueryClient();
  const locations = [...new Map(stations.map((s) => [s.location_id, s.location_name]))];
  const [name, setName] = useState("");
  const [location, setLocation] = useState(locations[0]![0]);
  const form = useAction(async () => {
    if (!name.trim()) {
      throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", {
        name: "Give this phone a name." satisfies Says,
      });
    }
    const { device_token } = await unwrap(
      session.api.POST("/gate/devices/register", {
        body: {
          name: name.trim(),
          platform: process.env.EXPO_OS as "ios" | "android" | "web",
          location_id: location,
        },
      }),
    );
    if (device_token) await secureDeviceStore.set(device_token);
    await Promise.all([
      queries.invalidateQueries({ queryKey: ["stations"] }),
      queries.invalidateQueries({ queryKey: ["me"] }),
    ]);
  });
  return (
    <>
      <Problem message={form.problem} />
      <Field
        label={t("Name of this phone")}
        hint={t("So that the supervisor recognizes it, for example Main gate 1")}
        autoCapitalize="sentences"
        maxLength={80}
        value={name}
        onChangeText={setName}
        problem={form.fields.name}
      />
      {locations.length > 1 && (
        <Choice
          label={t("Location")}
          options={locations.map(([value, label]) => ({ value, label }))}
          value={location}
          onChange={setLocation}
          problem={form.fields.location_id}
        />
      )}
      <Button label={t("Ask for approval")} busy={form.busy} onPress={form.run} />
    </>
  );
}
