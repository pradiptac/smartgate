import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useIsFocused } from "expo-router/react-navigation";
import { useEffect } from "react";
import { FlatList, StyleSheet, View } from "react-native";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { colors } from "@gatepass/design-tokens";
import {
  Button,
  Note,
  Problem,
  reason,
  Row,
  screen,
  StateLabel,
  useRefresh,
} from "@gatepass/mobile-ui";
import { momentAt } from "@gatepass/visits";

import { openVisit } from "@/links";
import { useNotifications } from "@/visits";

type Item = Schemas["Notification"];

const here = Intl.DateTimeFormat().resolvedOptions().timeZone;

export default function Notifications() {
  const { session } = useSession();
  const queries = useQueryClient();
  const list = useNotifications();
  const refresh = useRefresh(() => list.refetch());
  const focused = useIsFocused();
  const items = list.data?.pages.flatMap((page) => page.items) ?? [];
  const newest = items[0]?.created_at;
  const unread = list.data?.pages[0]?.unread ?? 0;
  const { mutate: read } = useMutation({
    mutationFn: (until: string) =>
      unwrap(session.api.POST("/employee/notifications/read", { body: { until } })),
    onSuccess: () => queries.invalidateQueries({ queryKey: ["notifications"] }),
  });
  // Whoever looks at the list has seen it. The marks stay until they leave.
  useEffect(() => {
    if (focused && newest && unread > 0) read(newest);
  }, [focused, newest, unread, read]);
  return (
    <FlatList
      style={screen.background}
      contentContainerStyle={styles.content}
      contentInsetAdjustmentBehavior="automatic"
      refreshControl={refresh}
      data={items}
      keyExtractor={(item) => item.id}
      renderItem={({ item }) => <Entry item={item} />}
      ListHeaderComponent={<Problem message={reason(list.error)} />}
      ListEmptyComponent={
        list.error ? undefined : (
          <Note>
            {list.isPending
              ? "Loading notifications"
              : "Nothing yet. You hear here about requests, when visitors arrive and leave, and about emergencies."}
          </Note>
        )
      }
      ListFooterComponent={
        list.hasNextPage ? (
          <Button
            look="quiet"
            label="Show more"
            busy={list.isFetchingNextPage}
            onPress={() => void list.fetchNextPage()}
          />
        ) : undefined
      }
    />
  );
}

function Entry({ item }: { item: Item }) {
  const elsewhere = item.type === "request_for_other";
  const open = item.booking_id && !elsewhere ? () => openVisit(item.booking_id!) : undefined;
  return (
    <View style={[styles.entry, item.type === "emergency" && styles.alarm]}>
      <Row
        title={item.title}
        detail={[
          item.body,
          elsewhere && "Answer it in GatePass administration, in a browser.",
          momentAt(item.created_at, here),
        ]
          .filter(Boolean)
          .join("\n")}
        onPress={open}
      >
        {!item.read_at && <StateLabel tone="waiting">New</StateLabel>}
      </Row>
    </View>
  );
}

const styles = StyleSheet.create({
  content: { ...StyleSheet.flatten(screen.content), gap: 10 },
  entry: {
    borderWidth: 1,
    borderColor: colors.line,
    borderRadius: 12,
    borderCurve: "continuous",
    backgroundColor: colors.card,
    overflow: "hidden",
  },
  alarm: { borderColor: colors.danger, borderWidth: 2, backgroundColor: colors.dangerSoft },
});
