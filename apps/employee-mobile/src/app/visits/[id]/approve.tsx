import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

import { RemarkScreen } from "@/components/answer";

export default function Approve() {
  const { session } = useSession();
  return (
    <RemarkScreen
      label="Message to the visitor (optional)"
      hint="For example: ask for me at the front desk."
      action="Approve visit"
      required={false}
      possible={(visit) => visit.request !== null}
      send={(visit, text) =>
        unwrap(
          session.api.POST("/employee/bookings/{id}/approve", {
            params: { path: { id: visit.id } },
            body: { request_id: visit.request!.id, comment: text || null },
          }),
        )
      }
    />
  );
}
