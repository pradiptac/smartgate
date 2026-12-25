import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

import { RemarkScreen } from "@/components/answer";

export default function Decline() {
  const { session } = useSession();
  return (
    <RemarkScreen
      label="Reason"
      hint="The visitor sees it."
      action="Decline visit"
      required
      possible={(visit) => visit.request !== null}
      send={(visit, comment) =>
        unwrap(
          session.api.POST("/employee/bookings/{id}/reject", {
            params: { path: { id: visit.id } },
            body: { request_id: visit.request!.id, comment },
          }),
        )
      }
    />
  );
}
