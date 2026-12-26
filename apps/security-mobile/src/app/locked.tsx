import { useQuery } from "@tanstack/react-query";
import { useEffect, useEffectEvent } from "react";
import { Text } from "react-native";

import { useSession } from "@gatepass/api-client/react";
import { useWords } from "@gatepass/language/react";
import { Button, PassScreen, Problem, styles, useAction, useMe } from "@gatepass/mobile-ui";

import { canUnlock, useLock } from "@/lock";

export default function Locked() {
  const { t } = useWords();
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
    <PassScreen issuer="GatePass Security" title={t("Locked")}>
      <Text style={styles.body}>
        {possible.data === false
          ? t("This phone has no screen lock, so GatePass can’t tell who holds it. Sign in again.")
          : me.data
            ? t("{name} is signed in.", { name: me.data.display_name })
            : t("Somebody is signed in.")}
      </Text>
      <Problem message={open.problem} />
      {possible.data && <Button label={t("Unlock")} busy={open.busy} onPress={open.run} />}
      <Button
        look={possible.data ? "quiet" : "primary"}
        label={t(possible.data ? "Sign in as somebody else" : "Sign in again")}
        onPress={() => void session.signOut()}
      />
    </PassScreen>
  );
}
