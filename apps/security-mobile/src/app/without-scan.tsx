import { router } from "expo-router";
import { useState } from "react";

import { ApiError } from "@gatepass/api-client";
import { Button, Field, Note, Problem, Screen, useAction } from "@gatepass/mobile-ui";

import { useDesk } from "@/desk";
import { useGate } from "@/gate";

/** The number of a pass stands in for its code. Everything else stays as it is. */
export default function WithoutScan() {
  const desk = useDesk();
  const { gate } = useGate();
  const [number, setNumber] = useState("");
  const [why, setWhy] = useState("");
  const form = useAction(async () => {
    const [pass_number, reason] = [number.trim(), why.trim()];
    if (!pass_number || !reason) {
      throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", {
        ...(!pass_number && { pass_number: "Enter the number of the pass." }),
        ...(!reason && { reason: "Enter a reason." }),
      });
    }
    await desk.look(gate!, desk.directionAt(gate!), { exception: { pass_number, reason } });
    router.replace("/decision");
  });
  return (
    <Screen>
      <Note>
        This replaces only the scan. The pass still has to be valid, and you see the person’s photo
        before you decide.
      </Note>
      <Field
        label="Number of the pass"
        hint="It is printed below the code, and reception can look it up."
        autoCapitalize="characters"
        value={number}
        onChangeText={setNumber}
        problem={form.fields.pass_number}
      />
      <Field
        label="Why can’t the code be scanned?"
        hint="It is kept with your name."
        autoCapitalize="sentences"
        autoCorrect
        multiline
        maxLength={300}
        value={why}
        onChangeText={setWhy}
        problem={form.fields.reason}
      />
      <Problem message={form.problem} />
      {gate && <Button label="Check pass" busy={form.busy} onPress={form.run} />}
    </Screen>
  );
}
