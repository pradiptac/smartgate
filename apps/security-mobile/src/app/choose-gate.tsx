import { router } from "expo-router";

import { useWords } from "@gatepass/language/react";
import { Row, Rows, Screen, StateLabel } from "@gatepass/mobile-ui";

import { useGate } from "@/gate";

export default function ChooseGate() {
  const { t } = useWords();
  const { open, gate, choose } = useGate();
  return (
    <Screen>
      <Rows>
        {open.map((one) => (
          <Row
            key={one.id}
            title={one.name}
            detail={one.location_name}
            onPress={() => {
              choose(one.id);
              router.back();
            }}
          >
            {one.id === gate?.id && <StateLabel tone="good">{t("You are here")}</StateLabel>}
          </Row>
        ))}
      </Rows>
    </Screen>
  );
}
