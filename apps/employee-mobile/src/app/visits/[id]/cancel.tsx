import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

import { RemarkScreen } from "@/components/answer";
import { changeable } from "@/visits";

export default function Cancel() {
  const { session } = useSession();
  return (
    <RemarkScreen
      label="Reason"
      hint="The visitor sees it."
      action="Cancel visit"
      required
      possible={changeable}
      send={(visit, reason) =>
        unwrap(
          session.api.POST("/employee/bookings/{id}/cancel", {
            params: { path: { id: visit.id } },
            body: { reason },
          }),
        )
      }
    />
  );
}
