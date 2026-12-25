import { randomUUID } from "expo-crypto";
import { createContext, use, useEffect, useRef, useState, type ReactNode } from "react";
import { AppState } from "react-native";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { allows, type Direction, type Station } from "@gatepass/visits";

import { useInsideChanged } from "./gate";
import { useLock } from "./lock";

/** What was shown to the operator, with what it takes to act on it. */
export interface Shown {
  preview: Schemas["ScanPreview"];
  gate: Station;
  direction: Direction;
  /** Repeats of one confirmation carry one key, so that they count once. */
  key: string;
  token?: string;
  /** Without a scan. */
  exception?: { pass_number: string; reason: string };
}

type Look = { token: string } | { exception: NonNullable<Shown["exception"]> };

/** Nobody stands at the gate this long. Whoever does is scanned again. */
const FORGET_AFTER = 2 * 60_000;
/** A code that the camera has not seen for this long has left. */
const GONE_AFTER = 4_000;

/**
 * The person at the gate, from the scan to the decision. All of it stays in memory and goes
 * with the decision: a code is never written to the phone, nor to the address of a screen.
 */
function useDeskState() {
  const { session } = useSession();
  const changed = useInsideChanged();
  const [wanted, setWanted] = useState<Direction>("entry");
  const [shown, setShown] = useState<Shown>();
  const [done, setDone] = useState<Schemas["Passage"] & { timezone: string }>();
  const { locked } = useLock();
  const deciding = useRef(false);
  const seen = useRef<{ text: string; timer: ReturnType<typeof setTimeout> }>(undefined);

  if (locked && (shown || done)) {
    setShown(undefined);
    setDone(undefined);
  }

  /** Whether the camera sees a code anew. One that stays in view counts once. */
  const isNew = (text: string) => {
    const same = seen.current?.text === text;
    clearTimeout(seen.current?.timer);
    seen.current = { text, timer: setTimeout(() => (seen.current = undefined), GONE_AFTER) };
    return !same;
  };
  const forgetCode = () => {
    clearTimeout(seen.current?.timer);
    seen.current = undefined;
  };
  const clear = () => {
    if (deciding.current) return;
    // The camera may still see the code that was just decided about.
    if (shown?.token) isNew(shown.token);
    setShown(undefined);
    setDone(undefined);
  };

  useEffect(() => {
    if (!shown) return;
    const forget = () => !deciding.current && setShown(undefined);
    const timer = setTimeout(forget, FORGET_AFTER);
    const watch = AppState.addEventListener(
      "change",
      (state) => state === "background" && forget(),
    );
    return () => {
      clearTimeout(timer);
      watch.remove();
    };
  }, [shown]);
  useEffect(() => () => clearTimeout(seen.current?.timer), []);

  return {
    shown,
    done,
    isNew,
    forgetCode,
    clear,
    directionAt: (gate: Station): Direction =>
      allows(gate, wanted) ? wanted : wanted === "entry" ? "exit" : "entry",
    setDirection: (direction: Direction) => {
      forgetCode();
      setWanted(direction);
    },
    /** Asks what a pass is good for. That lets nobody through. */
    look: async (gate: Station, direction: Direction, what: Look) => {
      const preview = await unwrap(
        session.api.POST("/gate/scan/validate", {
          body: {
            gate_id: gate.id,
            direction,
            ...("token" in what
              ? { qr_token: what.token }
              : { pass_number: what.exception.pass_number }),
          },
        }),
      );
      setDone(undefined);
      setShown({ preview, gate, direction, key: randomUUID(), ...what });
    },
    /** Lets the person through who was shown. The server checks everything again. */
    letThrough: async ({ gate, direction, key, token = "", exception }: Shown) => {
      deciding.current = true;
      const params = { header: { "Idempotency-Key": key } };
      const body = { gate_id: gate.id, qr_token: token };
      try {
        const passage = await unwrap(
          exception
            ? session.api.POST("/gate/manual-exception", {
                params,
                body: { gate_id: gate.id, direction, ...exception },
              })
            : direction === "entry"
              ? session.api.POST("/gate/entry/authorize", { params, body })
              : session.api.POST("/gate/exit/authorize", { params, body }),
        );
        if (token) isNew(token);
        setShown(undefined);
        setDone({ ...passage, timezone: gate.timezone });
      } finally {
        deciding.current = false;
      }
      void changed();
    },
  };
}

const DeskContext = createContext<ReturnType<typeof useDeskState> | null>(null);

export function Desk({ children }: { children: ReactNode }) {
  return <DeskContext value={useDeskState()}>{children}</DeskContext>;
}

export function useDesk() {
  const desk = use(DeskContext);
  if (!desk) throw new Error("useDesk needs a Desk above it");
  return desk;
}
