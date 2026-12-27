"use client";

import Link from "next/link";

import { useCan } from "@gatepass/web-ui";

import { BookingRules } from "./booking-rules";
import { CompanyAccounts } from "./company-accounts";
import { VisitTypes } from "./visit-types";
import { VisitorRules } from "./visitor-rules";

/** The rules that count at every location. */
export function Settings() {
  const can = useCan();
  return (
    <>
      <h1 className="text-3xl">Settings</h1>
      <p className="mt-2 max-w-prose text-muted">
        These rules count at every location. How long a pass works, and what it looks like, is under{" "}
        <Link href="/passes" className="text-accent underline">
          Passes
        </Link>
        .
      </p>
      <VisitTypes />
      <BookingRules />
      <VisitorRules />
      {can("sign_in.manage") && <CompanyAccounts />}
    </>
  );
}
