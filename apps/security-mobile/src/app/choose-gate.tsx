import { router } from "expo-router";

import { Row, Rows, Screen, StateLabel } from "@gatepass/mobile-ui";

import { useGate } from "@/gate";

export default function ChooseGate() {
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
            {one.id === gate?.id && <StateLabel tone="good">You are here</StateLabel>}
          </Row>
        ))}
      </Rows>
    </Screen>
  );
}
