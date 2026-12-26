import type { ReactNode } from "react";
import { Children, isValidElement } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";

import { colors } from "@gatepass/design-tokens";

import { styles as shared } from "./controls";

/** A heading and what belongs to it. */
export function Section({
  title,
  note,
  children,
}: {
  title: string;
  note?: string;
  children: ReactNode;
}) {
  return (
    <View style={styles.section}>
      <Text accessibilityRole="header" style={styles.heading}>
        {title}
      </Text>
      {note && <Text style={shared.hint}>{note}</Text>}
      {children}
    </View>
  );
}

/** Rows on one card, with a line between them. */
export function Rows({ children }: { children: ReactNode }) {
  const rows = Children.toArray(children).filter(isValidElement);
  return (
    <View style={styles.card}>
      {rows.map((row, i) => (
        <View key={row.key} style={i > 0 && styles.next}>
          {row}
        </View>
      ))}
    </View>
  );
}

/** One line of a list. `aside` stands in front, such as a time. */
export function Row({
  title,
  detail,
  aside,
  children,
  onPress,
}: {
  title: string;
  detail?: string | null;
  aside?: ReactNode;
  children?: ReactNode;
  onPress?: () => void;
}) {
  const content = (
    <>
      {aside}
      <View style={styles.grow}>
        <Text style={shared.label}>{title}</Text>
        {detail ? <Text style={shared.hint}>{detail}</Text> : null}
        {children}
      </View>
    </>
  );
  if (!onPress) return <View style={styles.row}>{content}</View>;
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [styles.row, pressed && styles.pressed]}
    >
      {content}
      <View style={styles.arrow} />
    </Pressable>
  );
}

/** A name and what it stands for, below each other so that large text has room. */
export function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <View style={styles.fact}>
      <Text style={shared.hint}>{name}</Text>
      {typeof children === "string" ? (
        <Text selectable style={shared.body}>
          {children}
        </Text>
      ) : (
        children
      )}
    </View>
  );
}

export type Tone = "good" | "bad" | "waiting" | "quiet";

/** A state in words. The colour only repeats what they say. */
export function StateLabel({ tone, children }: { tone: Tone; children: string }) {
  return (
    <View style={[styles.state, tones[tone]]}>
      <Text style={[styles.stateText, texts[tone]]}>{children}</Text>
    </View>
  );
}

export const Note = ({ children }: { children: string }) => (
  <Text style={shared.hint}>{children}</Text>
);

/** Something to notice before going on. */
export const Notice = ({ children }: { children: string }) => (
  <View style={styles.notice}>
    <Text style={shared.body}>{children}</Text>
  </View>
);

const styles = StyleSheet.create({
  section: { gap: 10 },
  heading: { fontSize: 20, fontWeight: "700", color: colors.ink },
  card: {
    borderRadius: 12,
    borderCurve: "continuous",
    borderWidth: 1,
    borderColor: colors.line,
    backgroundColor: colors.card,
    overflow: "hidden",
  },
  next: { borderTopWidth: 1, borderTopColor: colors.line },
  row: {
    flexDirection: "row",
    alignItems: "center",
    gap: 14,
    minHeight: 56,
    paddingHorizontal: 14,
    paddingVertical: 12,
  },
  pressed: { backgroundColor: colors.greenSoft },
  grow: { flex: 1, gap: 3 },
  arrow: {
    width: 9,
    height: 9,
    borderTopWidth: 2,
    borderRightWidth: 2,
    borderColor: colors.muted,
    transform: [{ rotate: "45deg" }],
  },
  fact: { paddingHorizontal: 14, paddingVertical: 10, gap: 2 },
  state: {
    alignSelf: "flex-start",
    borderWidth: 1,
    borderRadius: 6,
    borderCurve: "continuous",
    paddingHorizontal: 8,
    paddingVertical: 2,
  },
  stateText: { fontSize: 15, fontWeight: "600", color: colors.ink },
  notice: {
    borderLeftWidth: 4,
    borderLeftColor: colors.strap,
    borderRadius: 8,
    backgroundColor: colors.card,
    padding: 14,
  },
});

const tones = StyleSheet.create({
  good: { borderColor: colors.green, backgroundColor: colors.greenSoft },
  bad: { borderColor: colors.danger, backgroundColor: colors.dangerSoft },
  waiting: { borderColor: colors.strap, backgroundColor: colors.strapSoft },
  quiet: { borderColor: colors.line, backgroundColor: colors.concrete },
});

const texts = StyleSheet.create({
  good: { color: colors.greenDark },
  bad: { color: colors.danger },
  waiting: { color: colors.ink },
  quiet: { color: colors.muted },
});
