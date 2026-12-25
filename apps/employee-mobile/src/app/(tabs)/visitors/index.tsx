import { useState } from "react";
import { SectionList, StyleSheet, Text, View } from "react-native";

import { colors } from "@gatepass/design-tokens";
import {
  Button,
  Choice,
  Note,
  Problem,
  reason,
  Rows,
  Screen,
  screen,
  useRefresh,
  VisitRow,
} from "@gatepass/mobile-ui";

import { InsideRow } from "@/components/inside-row";
import { openVisit } from "@/links";
import { byDay, useAgenda, useInside } from "@/visits";

type Show = "upcoming" | "inside" | "past";

const choices: { value: Show; label: string }[] = [
  { value: "upcoming", label: "Coming up" },
  { value: "inside", label: "Inside" },
  { value: "past", label: "All" },
];

export default function Visitors() {
  const [show, setShow] = useState<Show>("upcoming");
  const choice = (
    <Choice label="Which visits" hideLabel options={choices} value={show} onChange={setShow} />
  );
  if (show === "inside") return <Inside choice={choice} />;
  return <Agenda key={show} which={show} choice={choice} />;
}

function Inside({ choice }: { choice: React.ReactElement }) {
  const inside = useInside();
  const items = inside.data?.items ?? [];
  return (
    <Screen refresh={() => inside.refetch()}>
      {choice}
      <Problem message={reason(inside.error)} />
      {inside.isPending && <Note>Loading</Note>}
      {inside.isSuccess && items.length === 0 && <Note>None of your visitors is inside.</Note>}
      {items.length > 0 && (
        <Rows>
          {items.map((visitor) => (
            <InsideRow key={visitor.visit_id} visitor={visitor} />
          ))}
        </Rows>
      )}
    </Screen>
  );
}

/** Visits under the day on which they are. The list only renders what shows. */
function Agenda({ which, choice }: { which: "upcoming" | "past"; choice: React.ReactElement }) {
  const agenda = useAgenda(which);
  const refresh = useRefresh(() => agenda.refetch());
  const empty = which === "past" ? "Nobody has visited you yet." : "No approved visits ahead.";
  return (
    <SectionList
      style={screen.background}
      contentContainerStyle={styles.content}
      contentInsetAdjustmentBehavior="automatic"
      refreshControl={refresh}
      sections={byDay(agenda.visits)}
      keyExtractor={(visit) => visit.id}
      stickySectionHeadersEnabled={false}
      renderSectionHeader={({ section }) => (
        <Text accessibilityRole="header" style={styles.day}>
          {section.day}
        </Text>
      )}
      renderItem={({ item, index, section }) => (
        <View
          style={[
            styles.item,
            index === 0 && styles.first,
            index === section.data.length - 1 && styles.last,
          ]}
        >
          <VisitRow visit={item} onPress={() => openVisit(item.id)} />
        </View>
      )}
      ListHeaderComponent={
        <View style={styles.head}>
          {choice}
          <Problem message={reason(agenda.error)} />
        </View>
      }
      ListEmptyComponent={
        agenda.error ? undefined : <Note>{agenda.isPending ? "Loading visits" : empty}</Note>
      }
      ListFooterComponent={
        agenda.hasNextPage ? (
          <View style={styles.foot}>
            <Button
              look="quiet"
              label="Show more"
              busy={agenda.isFetchingNextPage}
              onPress={() => void agenda.fetchNextPage()}
            />
          </View>
        ) : undefined
      }
    />
  );
}

const styles = StyleSheet.create({
  content: { ...StyleSheet.flatten(screen.content), gap: 0 },
  head: { gap: 14, marginBottom: 4 },
  foot: { marginTop: 20 },
  day: { fontSize: 20, fontWeight: "700", color: colors.ink, marginTop: 18, marginBottom: 8 },
  item: {
    borderWidth: 1,
    borderTopWidth: 0,
    borderColor: colors.line,
    backgroundColor: colors.card,
    overflow: "hidden",
  },
  first: {
    borderTopWidth: 1,
    borderTopLeftRadius: 12,
    borderTopRightRadius: 12,
    borderCurve: "continuous",
  },
  last: { borderBottomLeftRadius: 12, borderBottomRightRadius: 12, borderCurve: "continuous" },
});
