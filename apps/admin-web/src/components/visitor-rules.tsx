"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Contact } from "lucide-react";
import { useState } from "react";

import { ApiError, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Checkbox, Field, Problem, useForm, Saved, SectionTitle } from "@gatepass/web-ui";

/** What reception must ask for, and how long visitors' data is kept. */
export function VisitorRules() {
  const { session } = useSession();
  const queries = useQueryClient();
  const [saved, setSaved] = useState(false);
  const rules = useQuery({
    queryKey: ["visitor-policy"],
    queryFn: () => unwrap(session.api.GET("/reception/visitor-policy")),
  });
  const form = useForm(async (values) => {
    setSaved(false);
    const body = {
      contact_required: values.contact_required === "on",
      document_retention_days: Number(values.document_retention_days),
      visitor_retention_days: Number(values.visitor_retention_days),
    };
    await unwrap(session.api.PUT("/admin/visitor-policy", { body }));
    await queries.invalidateQueries({ queryKey: ["visitor-policy"] });
    setSaved(true);
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <section aria-labelledby="visitor-rules" className="mt-10">
      <SectionTitle id="visitor-rules" icon={Contact}>
        Visitors
      </SectionTitle>
      <Problem error={rules.error} />
      {rules.data && (
        <form noValidate onSubmit={form.onSubmit} className="panel mt-4 grid max-w-2xl gap-5">
          <Problem error={form.error} />
          <Checkbox
            name="contact_required"
            label="Reception must enter a mobile number or an email"
            hint="Turn this off if you also admit visitors who have neither."
            defaultChecked={rules.data.contact_required}
          />
          <Field
            label="Days to keep identity documents"
            hint="Then the files are deleted. The record of who verified them stays."
            name="document_retention_days"
            type="number"
            min={1}
            defaultValue={rules.data.document_retention_days}
            problem={problems.document_retention_days}
          />
          <Field
            label="Days to keep a visitor’s details after the last visit"
            hint="Then the name, contacts and photo are deleted. Past visits stay in the reports, but no longer say who came."
            name="visitor_retention_days"
            type="number"
            min={1}
            defaultValue={rules.data.visitor_retention_days}
            problem={problems.visitor_retention_days}
          />
          <p className="-mt-2 text-sm text-muted">
            A new period applies to documents and visits that are added from now on.
          </p>
          <div className="flex flex-wrap items-center gap-4">
            <Button type="submit" busy={form.busy}>
              Save rules
            </Button>
            <Saved>{saved && "Rules saved."}</Saved>
          </div>
        </form>
      )}
    </section>
  );
}
