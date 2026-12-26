import { useWords } from "@gatepass/language/react";
import { Note, Problem, reason, Screen } from "@gatepass/mobile-ui";

import { GateNotReady } from "@/components/gate-setup";
import { Scanner } from "@/components/scanner";
import { useGate } from "@/gate";

export default function Gate() {
  const { t } = useWords();
  const { stations, open, gate, ready } = useGate();
  if (gate && ready) return <Scanner key={gate.id} gate={gate} open={open} />;
  return (
    <Screen refresh={() => stations.refetch()}>
      {stations.data && ready ? (
        <GateNotReady stations={stations.data} />
      ) : (
        <>
          <Problem message={reason(stations.error)} />
          {!stations.error && <Note>{t("Loading your gates")}</Note>}
        </>
      )}
    </Screen>
  );
}
