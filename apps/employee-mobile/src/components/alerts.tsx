import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Linking } from "react-native";

import { useSession } from "@gatepass/api-client/react";
import { Button, Note, Problem, reason, Section, useAction } from "@gatepass/mobile-ui";

import { switchAlertsOff, switchAlertsOn, syncAlerts, type Alerts } from "@/alerts";

function useAlerts() {
  const { session } = useSession();
  const queries = useQueryClient();
  const state = useQuery({
    queryKey: ["alerts"],
    queryFn: () => syncAlerts(session),
    retry: false,
  });
  const keep = (next: Alerts) => queries.setQueryData(["alerts"], next);
  const on = useAction(async () => void keep(await switchAlertsOn(session)));
  const off = useAction(async () => void keep(await switchAlertsOff(session)));
  return { state, on, off };
}

/** On the first screen as long as somebody has yet to decide. */
export function AlertsOffer() {
  const { state, on } = useAlerts();
  if (state.data !== "off") return null;
  return (
    <Section
      title="Hear about visitors at once"
      note="Your phone can tell you about requests, and when a visitor arrives. Names never show on a locked screen."
    >
      <Problem message={on.problem} />
      <Button look="quiet" label="Turn on alerts" busy={on.busy} onPress={on.run} />
    </Section>
  );
}

export function AlertsSetting() {
  const { state, on, off } = useAlerts();
  return (
    <>
      <Problem message={reason(state.error) ?? on.problem ?? off.problem} />
      {state.isPending && <Note>Looking at the settings of the phone</Note>}
      {state.data === "unavailable" && (
        <Note>This version of the app can’t send alerts. Look under Notifications instead.</Note>
      )}
      {state.data === "blocked" && (
        <>
          <Note>Alerts from GatePass are switched off in the settings of the phone.</Note>
          <Button look="quiet" label="Open settings" onPress={() => void Linking.openSettings()} />
        </>
      )}
      {state.data === "on" && (
        <>
          <Note>On. They say what happened, and never who it is about.</Note>
          <Button look="quiet" label="Turn off alerts" busy={off.busy} onPress={off.run} />
        </>
      )}
      {(state.data === "off" || state.error) && (
        <Button label="Turn on alerts" busy={on.busy} onPress={on.run} />
      )}
    </>
  );
}
