import { useQuery } from "@tanstack/react-query";
import { randomUUID } from "expo-crypto";
import { router } from "expo-router";
import { useRef, useState } from "react";
import { View } from "react-native";

import { ApiError, createPublicClient, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Choice,
  Field,
  Note,
  Problem,
  reason,
  Screen,
  TimeFields,
  useAction,
  useMe,
} from "@gatepass/mobile-ui";
import { readTimes } from "@gatepass/visits";

import { about } from "@/about";
import { useVisitsChanged } from "@/visits";

const visitorApi = createPublicClient(about.baseUrl);
const empty = { full_name: "", mobile: "", email: "", organization: "", purpose: "" };

/** Invites somebody. The host's own invitation needs no further approval. */
export default function Invite() {
  const { session } = useSession();
  const changed = useVisitsChanged();
  const me = useMe();
  const [values, setValues] = useState(empty);
  const [chosen, setChosen] = useState<string>();
  const [category, setCategory] = useState("");
  const [times, setTimes] = useState({ day: "", from: "", until: "" });
  const [companions, setCompanions] = useState<string[]>([]);
  // One key for each invitation, so that a second try after a lost answer changes nothing.
  const attempt = useRef<{ body: string; key: string }>(undefined);
  const slug = me.data?.tenant.slug;
  // Employees can't read the organization, but may know what every visitor can see.
  const locations = useQuery({
    queryKey: ["public-locations", slug],
    enabled: Boolean(slug),
    queryFn: () =>
      unwrap(
        visitorApi.GET("/public/{tenantSlug}/locations", {
          params: { path: { tenantSlug: slug! } },
        }),
      ),
  });
  const categories = useQuery({
    queryKey: ["visit-categories"],
    queryFn: () => unwrap(session.api.GET("/reception/visit-categories")),
  });
  const open = locations.data?.items ?? [];
  const location = open.length === 1 ? open[0] : open.find((l) => l.id === chosen);
  const form = useAction(async () => {
    const text = Object.fromEntries(
      Object.entries(values).map(([key, value]) => [key, value.trim()]),
    ) as typeof values;
    const missing: Record<string, string> = {};
    if (!text.full_name) missing.full_name = "Enter the visitor's name.";
    if (!location) missing.location_id = "Choose a location.";
    if (!text.purpose) missing.purpose = "Say what the visit is about.";
    let when = { scheduled_start: "", scheduled_end: "" };
    try {
      when = readTimes(times, location?.timezone ?? "UTC");
    } catch (error) {
      Object.assign(missing, (error as ApiError).fields);
    }
    if (Object.keys(missing).length > 0) {
      throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", missing);
    }
    const body = {
      location_id: location!.id,
      purpose: text.purpose,
      category_id: category || null,
      visitor: {
        full_name: text.full_name,
        organization: text.organization || null,
        mobile: text.mobile || null,
        email: text.email || null,
      },
      companions: companions
        .map((name) => ({ full_name: name.trim() }))
        .filter(({ full_name }) => full_name),
      ...when,
    };
    const json = JSON.stringify(body);
    if (attempt.current?.body !== json) attempt.current = { body: json, key: randomUUID() };
    const { id } = await unwrap(
      session.api.POST("/employee/invitations", {
        params: { header: { "Idempotency-Key": attempt.current.key } },
        body,
      }),
    );
    await changed();
    router.replace({ pathname: "/visits/[id]", params: { id } });
  });
  const field = (key: keyof typeof values) => ({
    value: values[key],
    onChangeText: (value: string) => setValues({ ...values, [key]: value }),
    problem: form.fields[key],
  });
  return (
    <Screen>
      <Note>
        They get a message with the details and a link to send their identity document. You don’t
        have to approve the visit again.
      </Note>
      <Problem message={reason(locations.error ?? me.error)} />
      <Field label="Visitor’s full name" autoCapitalize="words" {...field("full_name")} />
      <Field label="Mobile number" keyboardType="phone-pad" {...field("mobile")} />
      <Field
        label="Email"
        hint="Enter a mobile number, an email address or both. The invitation goes there."
        keyboardType="email-address"
        {...field("email")}
      />
      <Field label="Organization (optional)" autoCapitalize="words" {...field("organization")} />
      {companions.map((name, i) => (
        <Field
          key={i}
          label={`Person ${i + 2}`}
          autoCapitalize="words"
          value={name}
          onChangeText={(text) =>
            setCompanions(companions.map((other, j) => (j === i ? text : other)))
          }
          problem={i === companions.length - 1 ? form.fields.companions : undefined}
        />
      ))}
      {companions.length < 10 && (
        <Button
          look="quiet"
          label="Add someone who comes along"
          onPress={() => setCompanions([...companions, ""])}
        />
      )}
      {open.length > 1 && (
        <Choice
          label="Location"
          options={open.map((l) => ({ value: l.id, label: l.name }))}
          value={chosen}
          onChange={setChosen}
          problem={form.fields.location_id}
        />
      )}
      <TimeFields
        value={times}
        onChange={setTimes}
        zone={location?.timezone}
        problems={form.fields}
      />
      {Boolean(categories.data?.items.length) && (
        <Choice
          label="Type of visit"
          options={[
            { value: "", label: "General visit" },
            ...categories.data!.items.map((c) => ({ value: c.id, label: c.name })),
          ]}
          value={category}
          onChange={setCategory}
        />
      )}
      <Field
        label="Purpose"
        autoCapitalize="sentences"
        autoCorrect
        maxLength={200}
        {...field("purpose")}
      />
      <View style={{ gap: 14 }}>
        <Problem message={form.problem} />
        <Button label="Send invitation" busy={form.busy} onPress={form.run} />
      </View>
    </Screen>
  );
}
