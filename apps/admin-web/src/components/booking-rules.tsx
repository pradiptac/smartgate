"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarDays } from "lucide-react";
import { useState } from "react";

import { ApiError, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Checkbox,
  Field,
  Problem,
  TextArea,
  useForm,
  Saved,
  SectionTitle,
} from "@gatepass/web-ui";

/** Whether visitors can book online, how long a host has to answer, and the privacy notice. */
export function BookingRules() {
  const { session } = useSession();
  const queries = useQueryClient();
  const [saved, setSaved] = useState(false);
  const rules = useQuery({
    queryKey: ["booking-policy"],
    queryFn: () => unwrap(session.api.GET("/admin/booking-policy")),
  });
  const form = useForm(async (values) => {
    setSaved(false);
    const body = {
      booking_enabled: values.booking_enabled === "on",
      approval_expiry_hours: Number(values.approval_expiry_hours),
      privacy_notice: values.privacy_notice || null,
    };
    await unwrap(session.api.PUT("/admin/booking-policy", { body }));
    await queries.invalidateQueries({ queryKey: ["booking-policy"] });
    setSaved(true);
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <section aria-labelledby="booking-rules" className="mt-10">
      <SectionTitle id="booking-rules" icon={CalendarDays}>
        Bookings
      </SectionTitle>
      <Problem error={rules.error} />
      {rules.data && (
        <form noValidate onSubmit={form.onSubmit} className="panel mt-4 grid max-w-2xl gap-5">
          <Problem error={form.error} />
          <Checkbox
            name="booking_enabled"
            label="Visitors can book online"
            hint="If you turn this off, only your employees and reception can book visits."
            defaultChecked={rules.data.booking_enabled}
          />
          <Field
            label="Hours to answer a request"
            hint="After that, or when the visit would begin, the request expires."
            name="approval_expiry_hours"
            type="number"
            min={1}
            max={720}
            defaultValue={rules.data.approval_expiry_hours}
            problem={problems.approval_expiry_hours}
          />
          <TextArea
            label="Privacy notice"
            hint="Visitors accept it before they send a request or a document. A changed notice applies to new requests."
            name="privacy_notice"
            maxLength={5000}
            defaultValue={rules.data.privacy_notice ?? ""}
            problem={problems.privacy_notice}
          />
          <div className="flex flex-wrap items-center gap-4">
            <Button type="submit" busy={form.busy}>
              Save booking rules
            </Button>
            <Saved>{saved && "Booking rules saved."}</Saved>
          </div>
        </form>
      )}
    </section>
  );
}
