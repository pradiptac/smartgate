"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";

import { ApiError, createPublicClient, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Field,
  Problem,
  readTimes,
  Select,
  TimeFields,
  useForm,
  useMe,
} from "@gatepass/web-ui";

const visitorApi = createPublicClient("/api/v1");

/** Invites somebody. The host's own invitation needs no further approval. */
export function Invite() {
  const { session } = useSession();
  const queries = useQueryClient();
  const router = useRouter();
  const me = useMe();
  const [chosen, setChosen] = useState("");
  const attempt = useRef<{ body: string; key: string }>(undefined);
  const slug = me.data?.tenant.slug;
  // Employees can't read the organization, but may know what every visitor can see.
  const locations = useQuery({
    queryKey: ["public-locations", slug],
    enabled: Boolean(slug),
    queryFn: () =>
      unwrap(
        visitorApi.GET("/public/{tenantSlug}/locations", {
          params: { path: { tenantSlug: slug! } },
        }),
      ),
  });
  const categories = useQuery({
    queryKey: ["visit-categories"],
    queryFn: () => unwrap(session.api.GET("/reception/visit-categories")),
  });
  const open = locations.data?.items ?? [];
  const location = open.length === 1 ? open[0] : open.find((l) => l.id === chosen);
  const form = useForm(async (values) => {
    const missing: Record<string, string> = {};
    if (!values.full_name) missing.full_name = "Enter the visitor's name.";
    if (!location) missing.location_id = "Choose a location.";
    if (!values.purpose) missing.purpose = "Say what the visit is about.";
    let times = {};
    try {
      times = readTimes(values, location?.timezone ?? "UTC");
    } catch (error) {
      Object.assign(missing, (error as ApiError).fields);
    }
    if (Object.keys(missing).length > 0) {
      throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", missing);
    }
    const body = {
      location_id: location!.id,
      purpose: values.purpose!,
      category_id: values.category || null,
      visitor: {
        full_name: values.full_name!,
        organization: values.organization || null,
        mobile: values.mobile || null,
        email: values.email || null,
      },
      ...(times as { scheduled_start: string; scheduled_end: string }),
    };
    // The same invitation keeps its key, so a second try after a lost answer changes nothing.
    const text = JSON.stringify(body);
    if (attempt.current?.body !== text) {
      attempt.current = { body: text, key: crypto.randomUUID() };
    }
    await unwrap(
      session.api.POST("/employee/invitations", {
        params: { header: { "Idempotency-Key": attempt.current.key } },
        body,
      }),
    );
    await queries.invalidateQueries({ queryKey: ["visits"] });
    router.push("/hosting");
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <>
      <Link href="/hosting" className="inline-flex min-h-11 items-center text-green underline">
        Your visitors
      </Link>
      <h1 className="mt-1 text-4xl">Invite a visitor</h1>
      <p className="mt-2 mb-8 max-w-prose text-muted">
        They get a message with the details and a link to send their identity document. You don’t
        have to approve the visit again.
      </p>
      <Problem error={locations.error ?? me.error} />
      {locations.data && (
        <form noValidate onSubmit={form.onSubmit} className="grid max-w-xl gap-5">
          <Problem error={form.error} />
          <Field
            label="Visitor’s full name"
            name="full_name"
            autoComplete="off"
            problem={problems.full_name}
          />
          <div className="grid gap-5 sm:grid-cols-2">
            <Field
              label="Mobile number"
              name="mobile"
              type="tel"
              autoComplete="off"
              problem={problems.mobile}
            />
            <Field
              label="Email"
              name="email"
              type="email"
              autoComplete="off"
              problem={problems.email}
            />
          </div>
          <p className="-mt-3 text-sm text-muted">
            Enter at least one of the two. The invitation goes there.
          </p>
          <Field
            label="Organization (optional)"
            name="organization"
            autoComplete="off"
            problem={problems.organization}
          />
          {open.length > 1 && (
            <Select
              label="Location"
              value={chosen}
              onChange={(event) => setChosen(event.target.value)}
              problem={problems.location_id}
            >
              <option value="">Choose a location</option>
              {open.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.name}
                </option>
              ))}
            </Select>
          )}
          <TimeFields zone={location?.timezone} error={form.error} />
          {Boolean(categories.data?.items.length) && (
            <Select label="Type of visit" name="category" defaultValue="">
              <option value="">General visit</option>
              {categories.data?.items.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          )}
          <Field
            label="Purpose"
            name="purpose"
            maxLength={200}
            autoComplete="off"
            problem={problems.purpose}
          />
          <div>
            <Button type="submit" busy={form.busy}>
              Send invitation
            </Button>
          </div>
        </form>
      )}
    </>
  );
}
