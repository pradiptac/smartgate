import { useEffect } from "react";
import { Text } from "react-native";

import { useWords } from "@gatepass/language/react";

import { Button, styles } from "./controls";
import { reportFailure } from "./failures";
import { PassScreen } from "./pass-screen";

/** Stands in for a screen that could not be shown. */
export function Failed({ app, error, retry }: { app: string; error: Error; retry: () => unknown }) {
  const { t } = useWords();
  useEffect(() => reportFailure(error), [error]);
  return (
    <PassScreen issuer={app} title={t("This screen has a fault")}>
      <Text style={styles.body}>
        {t(
          "It has been reported. What you saved before is safe. If trying again does not help, close the app and open it again.",
        )}
      </Text>
      <Button label={t("Try again")} onPress={() => void retry()} />
    </PassScreen>
  );
}
