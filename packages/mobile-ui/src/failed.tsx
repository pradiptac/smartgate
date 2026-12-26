import { useEffect } from "react";
import { Text } from "react-native";

import { Button, styles } from "./controls";
import { reportFailure } from "./failures";
import { PassScreen } from "./pass-screen";

/** Stands in for a screen that could not be shown. */
export function Failed({ app, error, retry }: { app: string; error: Error; retry: () => unknown }) {
  useEffect(() => reportFailure(error), [error]);
  return (
    <PassScreen issuer={app} title="This screen has a fault">
      <Text style={styles.body}>
        It has been reported. What you saved before is safe. If trying again does not help, close
        the app and open it again.
      </Text>
      <Button label="Try again" onPress={() => void retry()} />
    </PassScreen>
  );
}
