import { AccountDetails, Button, Fact, Rows, Screen, Section } from "@gatepass/mobile-ui";
import { gateName } from "@gatepass/visits";

import { useGate, useOutage } from "@/gate";
import { useLock } from "@/lock";

const states = {
  active: "Approved for scanning",
  pending: "Waits for the approval of a supervisor",
  revoked: "Revoked",
};

export default function Profile() {
  const { stations, gate, open } = useGate();
  const { lock } = useLock();
  const outage = useOutage();
  const status = stations.data?.device_status;
  return (
    <Screen>
      <Section title="This phone">
        <Rows>
          <Fact name="Scanning">{status ? states[status] : "Not registered"}</Fact>
          {gate && <Fact name="Gate">{gateName(gate, open)}</Fact>}
          <Fact name="Connection">{outage ?? "Connected to GatePass"}</Fact>
        </Rows>
        <Button look="quiet" label="Lock now" onPress={lock} />
      </Section>
      <Section
        title="Your account"
        note="Sign out at the end of your shift. The phone stays registered."
      >
        <AccountDetails />
      </Section>
    </Screen>
  );
}
