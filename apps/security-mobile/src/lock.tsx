import * as LocalAuthentication from "expo-local-authentication";
import { createContext, use, useEffect, useRef, useState, type ReactNode } from "react";
import { AppState, StyleSheet, View } from "react-native";

import { useSession } from "@gatepass/api-client/react";
import { useWords } from "@gatepass/language/react";

/** The app locks when it was away or untouched for this long. */
const AWAY = 60_000;
const IDLE = 10 * 60_000;

const LockContext = createContext({
  locked: true,
  lock: () => {},
  unlock: async () => {},
  /** Work without a touch, such as a scan. */
  touch: () => {},
});
export const useLock = () => use(LockContext);

/** Whether the phone itself can check who holds it. */
export const canUnlock = async () =>
  process.env.EXPO_OS !== "web" &&
  (await LocalAuthentication.getEnrolledLevelAsync()) !== LocalAuthentication.SecurityLevel.NONE;

/**
 * A phone at the gate gets put down and picked up by others. Whoever has just given a
 * password may work; every other way into an open session leads through the lock.
 */
export function AppLock({ children }: { children: ReactNode }) {
  const { t } = useWords();
  const { status } = useSession();
  const [locked, setLocked] = useState(true);
  const touched = useRef(0);
  const left = useRef<number>(undefined);
  const byPassword = status === "signed_out" || status === "mfa_verify" || status === "mfa_enroll";
  if (byPassword && locked) setLocked(false);
  const touch = () => void (touched.current = Date.now());

  useEffect(() => {
    if (status !== "signed_in" || locked) return;
    touched.current = Date.now();
    left.current = undefined;
    const check = () => {
      const away = left.current !== undefined && Date.now() - left.current > AWAY;
      if (away || Date.now() - touched.current > IDLE) setLocked(true);
    };
    const timer = setInterval(check, 5_000);
    const watch = AppState.addEventListener("change", (state) => {
      if (state === "background") left.current = Date.now();
      if (state !== "active") return;
      check();
      left.current = undefined;
    });
    return () => {
      clearInterval(timer);
      watch.remove();
    };
  }, [status, locked]);

  const unlock = async () => {
    const { success } = await LocalAuthentication.authenticateAsync({
      promptMessage: t("Unlock GatePass Security"),
    });
    if (success) setLocked(false);
  };
  return (
    <LockContext value={{ locked, lock: () => setLocked(true), unlock, touch }}>
      <View
        style={styles.all}
        onStartShouldSetResponderCapture={() => {
          touch();
          return false;
        }}
      >
        {children}
      </View>
    </LockContext>
  );
}

const styles = StyleSheet.create({ all: { flex: 1 } });
