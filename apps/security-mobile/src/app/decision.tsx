import { router } from "expo-router";
import { StatusBar } from "expo-status-bar";
import { useEffect, useEffectEvent, type ReactNode } from "react";
import {
  AccessibilityInfo,
  BackHandler,
  ScrollView,
  StyleSheet,
  Text,
  Vibration,
  View,
} from "react-native";
import { SafeAreaView, useSafeAreaInsets } from "react-native-safe-area-context";

import { colors } from "@gatepass/design-tokens";
import { useWords } from "@gatepass/language/react";
import {
  Button,
  Fact,
  Notice,
  Problem,
  Rows,
  screen,
  styles as shared,
  useAction,
} from "@gatepass/mobile-ui";
import { momentAt, timeAt, turnTo, verdict, visitTime } from "@gatepass/visits";

import { Face } from "@/components/face";
import { useDesk, type Shown } from "@/desk";
import { useLock } from "@/lock";

/** What a pass is good for, who shows it, and the question whether they may pass. */
export default function Decision() {
  const { shown, done } = useDesk();
  const over = !shown && !done;
  // Decided, or left alone for so long that the scan no longer counts.
  useEffect(() => {
    if (over) router.dismissTo("/");
  }, [over]);
  if (done) return <Done />;
  if (shown) return <Question key={shown.key} shown={shown} />;
  return <View style={screen.background} />;
}

function Question({ shown }: { shown: Shown }) {
  const words = useWords();
  const { t } = words;
  const { preview, gate, direction, exception } = shown;
  const desk = useDesk();
  const { touch } = useLock();
  const { refused, title, advice } = verdict(preview, direction, words);
  const other = shown.token ? turnTo(preview, direction, gate) : undefined;
  const confirm = useAction(() => desk.letThrough(shown));
  const turn = useAction(async (way: typeof direction) => {
    desk.setDirection(way);
    await desk.look(gate, way, { token: shown.token! });
  });
  const busy = confirm.busy || turn.busy;
  const next = () => {
    touch();
    if (!busy) desk.clear();
  };
  useEffect(() => {
    Vibration.vibrate(refused ? [0, 200, 120, 200] : 80);
    AccessibilityInfo.announceForAccessibility(`${title}. ${advice}`);
  }, [refused, title, advice]);
  const { visitor } = preview;
  const zone = preview.timezone ?? "UTC";
  return (
    <Page
      tone={refused ? "bad" : "good"}
      title={title}
      advice={advice}
      onBack={next}
      buttons={
        <>
          {!refused && (
            <Button
              label={t(direction === "entry" ? "Let in" : "Let out")}
              busy={busy}
              onPress={confirm.run}
            />
          )}
          {other && (
            <Button
              label={t(other === "exit" ? "They are going out" : "They are coming in")}
              busy={busy}
              onPress={() => turn.run(other)}
            />
          )}
          <Button
            look="quiet"
            label={t(
              refused ? "Scan the next" : direction === "entry" ? "Do not let in" : "Not now",
            )}
            busy={busy}
            onPress={next}
          />
        </>
      }
    >
      <Problem message={confirm.problem ?? turn.problem} />
      {visitor?.watch && (
        <Notice>{t("Call your supervisor before you decide about this person.")}</Notice>
      )}
      {visitor && (
        <>
          <View style={styles.person}>
            <Face key={visitor.pass_number} person={visitor} size={132} />
            <View style={styles.grow}>
              <Text style={styles.name}>{visitor.full_name}</Text>
              {[visitor.organization, visitor.category].filter(Boolean).map((text) => (
                <Text key={text} style={shared.body}>
                  {text}
                </Text>
              ))}
              {!visitor.photo_url && <Text style={shared.label}>{t("There is no photo.")}</Text>}
            </View>
          </View>
          <Rows>
            <Fact name={t("Visits")}>
              {[visitor.meeting_person, visitor.department].filter(Boolean).join(", ")}
            </Fact>
            <Fact name={t("Purpose")}>{visitor.purpose}</Fact>
            <Fact name={t("Time")}>
              {visitTime(visitor.scheduled_start, visitor.scheduled_end, zone, words)}
            </Fact>
            {visitor.checked_in_at && (
              <Fact name={t("Came in")}>{momentAt(visitor.checked_in_at, zone, words)}</Fact>
            )}
            <Fact name={t("Pass")}>{visitor.pass_number}</Fact>
            {exception && <Fact name={t("Without a scan")}>{exception.reason}</Fact>}
          </Rows>
        </>
      )}
    </Page>
  );
}

function Done() {
  const words = useWords();
  const { t } = words;
  const { done, clear } = useDesk();
  const passage = done!;
  const title = t(passage.direction === "entry" ? "{name} is in" : "{name} has left", {
    name: passage.full_name,
  });
  useEffect(() => AccessibilityInfo.announceForAccessibility(title), [title]);
  return (
    <Page
      tone="good"
      title={title}
      advice={t("Recorded at {time}.", { time: timeAt(passage.at, passage.timezone, words) })}
      onBack={clear}
      buttons={<Button label={t("Scan the next")} onPress={clear} />}
    />
  );
}

/** A coloured head that can be read from a distance, and buttons that never scroll away. */
function Page({
  tone,
  title,
  advice,
  buttons,
  onBack,
  children,
}: {
  tone: "good" | "bad";
  title: string;
  advice: string;
  buttons: ReactNode;
  onBack: () => void;
  children?: ReactNode;
}) {
  const { top } = useSafeAreaInsets();
  const goBack = useEffectEvent(onBack);
  useEffect(() => {
    if (process.env.EXPO_OS !== "android") return;
    const back = BackHandler.addEventListener("hardwareBackPress", () => {
      goBack();
      return true;
    });
    return () => back.remove();
  }, []);
  return (
    <View style={screen.background}>
      <StatusBar style="light" />
      <View style={[styles.head, styles[tone], { paddingTop: top + 20 }]}>
        <Text accessibilityRole="header" style={styles.title}>
          {title}
        </Text>
        <Text style={styles.advice}>{advice}</Text>
      </View>
      <ScrollView style={styles.grow} contentContainerStyle={screen.content}>
        {children}
      </ScrollView>
      <SafeAreaView edges={["bottom"]} style={styles.foot}>
        <View style={styles.buttons}>{buttons}</View>
      </SafeAreaView>
    </View>
  );
}

const styles = StyleSheet.create({
  head: { paddingHorizontal: 20, paddingBottom: 20, gap: 6 },
  good: { backgroundColor: colors.green },
  bad: { backgroundColor: colors.danger },
  title: { fontSize: 34, fontWeight: "700", color: colors.card },
  advice: { fontSize: 18, lineHeight: 25, color: colors.card },
  person: { flexDirection: "row", gap: 16 },
  grow: { flex: 1 },
  name: { fontSize: 24, fontWeight: "700", color: colors.ink },
  foot: { borderTopWidth: 1, borderTopColor: colors.line, backgroundColor: colors.card },
  buttons: { padding: 16, gap: 10, width: "100%", maxWidth: 640, alignSelf: "center" },
});
