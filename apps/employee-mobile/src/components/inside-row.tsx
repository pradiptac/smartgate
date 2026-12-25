import type { Schemas } from "@gatepass/api-client";
import { Row, StateLabel, Times } from "@gatepass/mobile-ui";
import { timeAt } from "@gatepass/visits";

import { openVisit } from "@/links";

/** Somebody who is inside, with the time at which they came in. */
export function InsideRow({ visitor }: { visitor: Schemas["InsideVisitor"] }) {
  return (
    <Row
      aside={<Times from={timeAt(visitor.checked_in_at, visitor.timezone)} />}
      title={visitor.full_name}
      detail={`Came in at ${visitor.gate_name}, ${visitor.location_name}`}
      onPress={() => openVisit(visitor.booking_id)}
    >
      {visitor.overdue && <StateLabel tone="bad">Stays longer than planned</StateLabel>}
    </Row>
  );
}
