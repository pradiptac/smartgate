import { CameraView, useCameraPermissions } from "expo-camera";
import { useLayoutEffect, useRef, useState } from "react";
import { Linking, Pressable, StyleSheet, Text, View } from "react-native";

import { colors } from "@gatepass/design-tokens";
import { useWords } from "@gatepass/language/react";
import { Button, Section, styles as shared } from "@gatepass/mobile-ui";

/** Shows what the camera sees and reports the codes in it, again and again. */
export function CodeCamera({
  paused,
  message,
  onRead,
}: {
  paused: boolean;
  message?: string;
  onRead: (text: string) => void;
}) {
  const { t } = useWords();
  const [permission, ask] = useCameraPermissions();
  const [light, setLight] = useState(false);
  const [broken, setBroken] = useState(false);
  // The camera may hold on to an old callback, which would scan in the old direction.
  const read = useRef(onRead);
  useLayoutEffect(() => {
    read.current = onRead;
  });
  if (!permission) return null;
  if (!permission.granted) {
    return (
      <Section title={t("GatePass needs the camera")}>
        <Text style={shared.body}>
          {t("It reads the codes on passes. It takes no pictures and keeps none.")}
        </Text>
        {permission.canAskAgain ? (
          <Button label={t("Allow the camera")} onPress={() => void ask()} />
        ) : (
          <>
            <Text style={shared.body}>
              {t("The camera is switched off for GatePass in the settings of the phone.")}
            </Text>
            <Button label={t("Open settings")} onPress={() => void Linking.openSettings()} />
          </>
        )}
      </Section>
    );
  }
  return (
    <View style={styles.frame}>
      <CameraView
        style={StyleSheet.absoluteFill}
        facing="back"
        enableTorch={light && !paused}
        barcodeScannerSettings={{ barcodeTypes: ["qr"] }}
        onBarcodeScanned={paused ? undefined : ({ data }) => read.current(data)}
        onMountError={() => setBroken(true)}
      />
      {(paused || broken) && <View style={[StyleSheet.absoluteFill, styles.dim]} />}
      <View style={styles.foot}>
        <Text accessibilityLiveRegion="polite" style={styles.message}>
          {broken
            ? t("The camera does not work. Close the app and open it again.")
            : (message ?? t(paused ? "Paused" : "Hold the code in front of the camera"))}
        </Text>
        <Pressable
          accessibilityRole="switch"
          accessibilityLabel={t("Flashlight")}
          accessibilityState={{ checked: light }}
          aria-checked={light}
          onPress={() => setLight(!light)}
          style={[styles.light, light && styles.lightOn]}
        >
          <Text style={[styles.lightText, light && styles.lightOnText]}>
            {t(light ? "Light is on" : "Light")}
          </Text>
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  frame: {
    aspectRatio: 0.86,
    borderRadius: 18,
    borderCurve: "continuous",
    overflow: "hidden",
    backgroundColor: colors.ink,
    justifyContent: "flex-end",
  },
  dim: { backgroundColor: colors.ink, opacity: 0.7 },
  foot: {
    flexDirection: "row",
    alignItems: "center",
    gap: 12,
    padding: 12,
    backgroundColor: colors.ink,
  },
  message: { flex: 1, fontSize: 17, color: colors.card },
  light: {
    minHeight: 46,
    justifyContent: "center",
    paddingHorizontal: 16,
    borderRadius: 10,
    borderCurve: "continuous",
    borderWidth: 1,
    borderColor: colors.card,
  },
  lightOn: { backgroundColor: colors.strap, borderColor: colors.strap },
  lightText: { fontSize: 17, fontWeight: "600", color: colors.card },
  lightOnText: { color: colors.ink },
});
