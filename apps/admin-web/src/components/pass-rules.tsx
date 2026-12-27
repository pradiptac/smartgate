"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Clock } from "lucide-react";
import { useState } from "react";

import { ApiError, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Field, Problem, useForm, Saved, SectionTitle } from "@gatepass/web-ui";

/** How long before and after a visit its passes work. */
export function PassRules() {
  const { session } = useSession();
  const queries = useQueryClient();
  const [saved, setSaved] = useState(false);
  const rules = useQuery({
    queryKey: ["pass-policy"],
    queryFn: () => unwrap(session.api.GET("/admin/pass-policy")),
  });
  const form = useForm(async (values) => {
    setSaved(false);
    const body = {
      early_entry_minutes: Number(values.early_entry_minutes),
      grace_minutes: Number(values.grace_minutes),
      late_minutes: Number(values.late_minutes),
    };
    await unwrap(session.api.PUT("/admin/pass-policy", { body }));
    await queries.invalidateQueries({ queryKey: ["pass-policy"] });
    setSaved(true);
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <section aria-labelledby="pass-rules" className="mt-10">
      <SectionTitle id="pass-rules" icon={Clock}>
        When passes work
      </SectionTitle>
      <Problem error={rules.error} />
      {rules.data && (
        <form noValidate onSubmit={form.onSubmit} className="panel mt-4 grid max-w-2xl gap-5">
          <Problem error={form.error} />
          <Field
            label="Minutes before the visit begins"
            hint="Visitors can come in this early."
            name="early_entry_minutes"
            type="number"
            min={0}
            max={1440}
            defaultValue={rules.data.early_entry_minutes}
            problem={problems.early_entry_minutes}
          />
          <Field
            label="Minutes after the visit ends"
            hint="Nobody can come in later than this. Leaving is always possible."
            name="grace_minutes"
            type="number"
            min={0}
            max={1440}
            defaultValue={rules.data.grace_minutes}
            problem={problems.grace_minutes}
          />
          <Field
            label="Minutes until a visitor counts as late to leave"
            hint="Counted from the end of the visit. Then the person they met and those who can record exits are told."
            name="late_minutes"
            type="number"
            min={0}
            max={1440}
            defaultValue={rules.data.late_minutes}
            problem={problems.late_minutes}
          />
          <div className="flex flex-wrap items-center gap-4">
            <Button type="submit" busy={form.busy}>
              Save times
            </Button>
            <Saved>{saved && "Saved. Passes that were issued earlier keep their times."}</Saved>
          </div>
        </form>
      )}
    </section>
  );
}
