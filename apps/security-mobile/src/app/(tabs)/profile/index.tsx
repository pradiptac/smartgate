import type { Text } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";
import { AccountDetails, Button, Fact, Rows, Screen, Section } from "@gatepass/mobile-ui";
import { gateName } from "@gatepass/visits";

import { useGate, useOutage } from "@/gate";
import { LanguageChoice } from "@/language";
import { useLock } from "@/lock";

const states: Record<"active" | "pending" | "revoked", Text> = {
  active: "Approved for scanning",
  pending: "Waits for the approval of a supervisor",
  revoked: "Revoked",
};

export default function Profile() {
  const { t } = useWords();
  const { stations, gate, open } = useGate();
  const { lock } = useLock();
  const outage = useOutage();
  const status = stations.data?.device_status;
  return (
    <Screen>
      <Section title={t("This phone")}>
        <Rows>
          <Fact name={t("Scanning")}>{t(status ? states[status] : "Not registered")}</Fact>
          {gate && <Fact name={t("Gate")}>{gateName(gate, open)}</Fact>}
          <Fact name={t("Connection")}>{t(outage ?? "Connected to GatePass")}</Fact>
        </Rows>
        <Button look="quiet" label={t("Lock now")} onPress={lock} />
        <LanguageChoice />
      </Section>
      <Section
        title={t("Your account")}
        note={t("Sign out at the end of your shift. The phone stays registered.")}
      >
        <AccountDetails />
      </Section>
    </Screen>
  );
}
