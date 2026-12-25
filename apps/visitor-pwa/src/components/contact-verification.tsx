"use client";

import { useState } from "react";

import { unwrap } from "@gatepass/api-client";
import { Button, CodeField, Field, PassCard, Problem, useForm } from "@gatepass/web-ui";

import { api } from "./api";

export interface Tenant {
  name: string;
  slug: string;
  brand_color: string | null;
  privacy_notice: string | null;
  privacy_notice_version: number;
}
type ContactType = "mobile" | "email";
/** A number or address with the proof that the visitor controls it. */
export interface VerifiedContact {
  type: ContactType;
  value: string;
  verification_token: string;
}
interface Challenge {
  id: string;
  type: ContactType;
  value: string;
}

/** Proves that a visitor can be reached on the number or address they give. */
export function ContactVerification({
  tenant,
  onVerified,
}: {
  tenant: Tenant;
  onVerified: (contact: VerifiedContact) => void;
}) {
  const [challenge, setChallenge] = useState<Challenge>();
  const card = { issuer: tenant.name, strapColor: tenant.brand_color };
  if (challenge) {
    return (
      <PassCard {...card} title="Enter the code">
        <CodeStep
          tenant={tenant.slug}
          challenge={challenge}
          onVerified={onVerified}
          onBack={() => setChallenge(undefined)}
        />
      </PassCard>
    );
  }
  return (
    <PassCard {...card} title="How can we reach you?">
      <ContactStep tenant={tenant} onSent={setChallenge} />
    </PassCard>
  );
}

function ContactStep({ tenant, onSent }: { tenant: Tenant; onSent: (c: Challenge) => void }) {
  const [type, setType] = useState<ContactType>("mobile");
  const form = useForm(async ({ value = "" }) => {
    const body = { tenant: tenant.slug, type, value };
    const sent = await unwrap(api.POST("/auth/visitor/challenge", { body }));
    onSent({ id: sent.challenge_id, type, value });
  });
  return (
    <form onSubmit={form.onSubmit} className="grid gap-5">
      <p>We send you a code, and tell you there when your visit is approved.</p>
      <Problem error={form.error} />
      <fieldset className="grid grid-cols-2 gap-2">
        <legend className="mb-1.5 font-semibold">Send it by</legend>
        {(["mobile", "email"] as const).map((option) => (
          <label
            key={option}
            className="flex min-h-11 items-center gap-2 rounded-lg border border-muted px-3 has-checked:border-green has-checked:bg-green-soft has-focus-visible:outline-3 has-focus-visible:outline-green"
          >
            <input
              type="radio"
              name="type"
              className="size-4 accent-green"
              checked={type === option}
              onChange={() => setType(option)}
            />
            {option === "mobile" ? "Text message" : "Email"}
          </label>
        ))}
      </fieldset>
      {type === "mobile" ? (
        <Field
          key="mobile"
          label="Mobile number"
          hint="Start with + and the country code if it is not a local number."
          name="value"
          type="tel"
          autoComplete="tel"
          required
        />
      ) : (
        <Field
          key="email"
          label="Email address"
          name="value"
          type="email"
          autoComplete="email"
          required
        />
      )}
      <Button type="submit" busy={form.busy}>
        Send code
      </Button>
      {tenant.privacy_notice && (
        <details className="text-sm">
          <summary className="min-h-6 cursor-pointer text-green underline">
            How {tenant.name} uses your details
          </summary>
          <p className="mt-2 whitespace-pre-line">{tenant.privacy_notice}</p>
        </details>
      )}
    </form>
  );
}

function CodeStep({
  tenant,
  challenge,
  onVerified,
  onBack,
}: {
  tenant: string;
  challenge: Challenge;
  onVerified: (contact: VerifiedContact) => void;
  onBack: () => void;
}) {
  const form = useForm(async ({ code = "" }) => {
    const body = { tenant, challenge_id: challenge.id, code: code.replaceAll(" ", "") };
    const { verification_token } = await unwrap(api.POST("/auth/visitor/verify", { body }));
    onVerified({ type: challenge.type, value: challenge.value, verification_token });
  });
  return (
    <form onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      <CodeField
        label="Code"
        hint={`We sent 6 digits to ${challenge.value}. They work for 10 minutes.`}
      />
      <Button type="submit" busy={form.busy}>
        Verify
      </Button>
      <Button look="quiet" onClick={onBack}>
        Change {challenge.type === "mobile" ? "number" : "address"} or send again
      </Button>
    </form>
  );
}
