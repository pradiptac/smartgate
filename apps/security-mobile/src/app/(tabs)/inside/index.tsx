import { router } from "expo-router";
import { FlatList } from "react-native";

import {
  Note,
  Problem,
  reason,
  Row,
  Rows,
  screen,
  StateLabel,
  useCan,
  useRefresh,
} from "@gatepass/mobile-ui";
import { cameAt, overdueFirst, shortTime } from "@gatepass/visits";

import { Face } from "@/components/face";
import { useInside } from "@/gate";

export default function Inside() {
  const inside = useInside();
  const can = useCan();
  const refresh = useRefresh(() => inside.refetch());
  return (
    <FlatList
      style={screen.background}
      contentContainerStyle={[screen.content, { gap: 10 }]}
      contentInsetAdjustmentBehavior="automatic"
      refreshControl={refresh}
      data={overdueFirst(inside.data?.items ?? [])}
      keyExtractor={(person) => person.visit_id}
      ListHeaderComponent={<Problem message={reason(inside.error)} />}
      ListEmptyComponent={
        inside.error ? undefined : (
          <Note>{inside.isPending ? "Loading" : "No visitor is inside."}</Note>
        )
      }
      renderItem={({ item: person }) => (
        <Rows>
          <Row
            aside={<Face person={person} size={52} />}
            title={person.full_name}
            detail={[
              [person.organization, `visits ${person.meeting_person}`].filter(Boolean).join(", "),
              `In since ${cameAt(person)}, ${person.location_name}`,
            ].join("\n")}
            onPress={
              can("visitor.manual_checkout")
                ? () =>
                    router.push({ pathname: "/exit/[visit]", params: { visit: person.visit_id } })
                : undefined
            }
          >
            {person.overdue && (
              <StateLabel tone="waiting">
                {`Should have left by ${shortTime(person.scheduled_end, person.timezone)}`}
              </StateLabel>
            )}
          </Row>
        </Rows>
      )}
    />
  );
}
