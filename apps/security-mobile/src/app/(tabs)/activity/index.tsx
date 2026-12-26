import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { useState } from "react";
import { FlatList, View } from "react-native";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import type { Text } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";
import {
  Button,
  Choice,
  Note,
  Problem,
  reason,
  Row,
  Rows,
  screen,
  StateLabel,
  useRefresh,
} from "@gatepass/mobile-ui";
import { momentAt, whatHappened } from "@gatepass/visits";

type Event = Schemas["GateEvent"];
type Filter = "all" | Event["event_type"];

const filters: { value: Filter; label: Text }[] = [
  { value: "all", label: "All" },
  { value: "entry", label: "Came in" },
  { value: "exit", label: "Went out" },
  { value: "denied", label: "Refused" },
  { value: "manual_exception", label: "Without a scan" },
];

/** Everything that happened at the gates, refused scans included. */
export default function Activity() {
  const words = useWords();
  const { t, tell } = words;
  const { session } = useSession();
  const [filter, setFilter] = useState<Filter>("all");
  const type = filter === "all" ? undefined : filter;
  const list = useInfiniteQuery({
    queryKey: ["gate-events", { type }],
    queryFn: ({ pageParam }) =>
      unwrap(session.api.GET("/gate/events", { params: { query: { type, cursor: pageParam } } })),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
    refetchInterval: 20_000,
  });
  const refresh = useRefresh(() => list.refetch());
  return (
    <FlatList
      style={screen.background}
      contentContainerStyle={[screen.content, { gap: 10 }]}
      contentInsetAdjustmentBehavior="automatic"
      refreshControl={refresh}
      data={list.data?.pages.flatMap((page) => page.items) ?? []}
      keyExtractor={(event) => event.id}
      ListHeaderComponent={
        <View style={{ gap: 14 }}>
          <Choice
            label={t("What happened")}
            hideLabel
            options={filters.map(({ value, label }) => ({ value, label: t(label) }))}
            value={filter}
            onChange={setFilter}
          />
          <Problem message={reason(list.error)} />
        </View>
      }
      ListEmptyComponent={
        list.error ? undefined : (
          <Note>
            {t(
              list.isPending
                ? "Loading activity"
                : type
                  ? "Nothing matches."
                  : "Nothing has happened yet.",
            )}
          </Note>
        )
      }
      ListFooterComponent={
        list.hasNextPage ? (
          <Button
            look="quiet"
            label={t("Show more")}
            busy={list.isFetchingNextPage}
            onPress={() => void list.fetchNextPage()}
          />
        ) : undefined
      }
      renderItem={({ item: event }) => (
        <Rows>
          <Row
            title={event.full_name ?? t("Somebody unknown")}
            detail={[
              event.message && tell(event.message),
              event.reason && t("Reason: {reason}", { reason: event.reason }),
              `${momentAt(event.at, event.timezone, words)}, ${event.gate_name}`,
              event.operator,
            ]
              .filter(Boolean)
              .join("\n")}
          >
            <StateLabel tone={event.event_type === "denied" ? "bad" : "quiet"}>
              {whatHappened(event, words)}
            </StateLabel>
          </Row>
        </Rows>
      )}
    />
  );
}
