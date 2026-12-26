import { router } from "expo-router";

import { useWords } from "@gatepass/language/react";
import { Button, Notice, Screen } from "@gatepass/mobile-ui";

export default function NotFound() {
  const { t } = useWords();
  return (
    <Screen>
      <Notice>{t("This link does not lead anywhere in GatePass.")}</Notice>
      <Button label={t("Go to the start")} onPress={() => router.replace("/")} />
    </Screen>
  );
}
