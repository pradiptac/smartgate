import { router } from "expo-router";

import { Button, Notice, Screen } from "@gatepass/mobile-ui";

export default function NotFound() {
  return (
    <Screen>
      <Notice>This link does not lead anywhere in GatePass.</Notice>
      <Button label="Go to the start" onPress={() => router.replace("/")} />
    </Screen>
  );
}
