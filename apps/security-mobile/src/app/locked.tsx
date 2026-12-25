import { useQuery } from "@tanstack/react-query";
import { useEffect, useEffectEvent } from "react";
import { Text } from "react-native";

import { useSession } from "@gatepass/api-client/react";
import { Button, PassScreen, Problem, styles, useAction, useMe } from "@gatepass/mobile-ui";

import { canUnlock, useLock } from "@/lock";

export default function Locked() {
  const { session } = useSession();
  const { unlock } = useLock();
  const me = useMe();
  const possible = useQuery({ queryKey: ["can-unlock"], queryFn: canUnlock });
  const open = useAction(unlock);
  const ask = useEffectEvent(open.run);
  useEffect(() => {
    if (possible.data) ask();
  }, [possible.data]);
  return (
    <PassScreen issuer="GatePass Security" title="Locked">
      <Text style={styles.body}>
        {possible.data === false
          ? "This phone has no screen lock, so GatePass can’t tell who holds it. Sign in again."
          : me.data
            ? `${me.data.display_name} is signed in.`
            : "Somebody is signed in."}
      </Text>
      <Problem message={open.problem} />
      {possible.data && <Button label="Unlock" busy={open.busy} onPress={open.run} />}
      <Button
        look={possible.data ? "quiet" : "primary"}
        label={possible.data ? "Sign in as somebody else" : "Sign in again"}
        onPress={() => void session.signOut()}
      />
    </PassScreen>
  );
}
