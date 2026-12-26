import { router } from "expo-router";
import { useIsFocused } from "expo-router/react-navigation";

import { useWords } from "@gatepass/language/react";
import {
  Button,
  Choice,
  Notice,
  Problem,
  Row,
  Rows,
  Screen,
  useAction,
  useCan,
} from "@gatepass/mobile-ui";
import { allows, directions, type Station } from "@gatepass/visits";

import { useDesk } from "@/desk";
import { useOutage } from "@/gate";
import { useLock } from "@/lock";

import { CodeCamera } from "./code-camera";

/** Reads codes at a gate. What a code is good for shows on the next screen. */
export function Scanner({ gate, open }: { gate: Station; open: Station[] }) {
  const { t } = useWords();
  const desk = useDesk();
  const can = useCan();
  const { touch } = useLock();
  const focused = useIsFocused();
  const outage = useOutage();
  const direction = desk.directionAt(gate);
  const scan = useAction(async (text: string) => {
    touch();
    await desk.look(gate, direction, { token: text.trim() });
    router.push("/decision");
  });
  const withoutScan = can(
    direction === "entry" ? "gate.exception.authorize" : "visitor.manual_checkout",
  );
  const ways = (["entry", "exit"] as const).filter((way) => allows(gate, way));
  return (
    <Screen>
      {outage && (
        <Notice>
          {`${t(outage)} ${t("Nobody can be checked until it is back. Follow the procedure of your organization.")}`}
        </Notice>
      )}
      {open.length > 1 && (
        <Rows>
          <Row
            title={gate.name}
            detail={`${gate.location_name}. ${t("Change the gate")}`}
            onPress={() => router.push("/choose-gate")}
          />
        </Rows>
      )}
      <Choice
        label={open.length > 1 ? t("Direction") : gate.name}
        hideLabel={open.length > 1}
        options={ways.map((value) => ({ value, label: t(directions[value]) }))}
        value={direction}
        onChange={desk.setDirection}
      />
      {scan.problem ? (
        <>
          <Problem message={scan.problem} />
          <Button
            label={t("Scan again")}
            onPress={() => {
              desk.forgetCode();
              scan.reset();
            }}
          />
        </>
      ) : (
        focused && (
          <CodeCamera
            paused={scan.busy || Boolean(outage)}
            message={scan.busy ? t("Checking the pass") : undefined}
            onRead={(text) => {
              if (text.trim() && desk.isNew(text)) scan.run(text);
            }}
          />
        )
      )}
      {withoutScan && (
        <Button
          look="quiet"
          label={t("No code to scan")}
          onPress={() => router.push("/without-scan")}
        />
      )}
    </Screen>
  );
}
