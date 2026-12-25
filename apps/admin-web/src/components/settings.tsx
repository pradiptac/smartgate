"use client";

import Link from "next/link";

import { BookingRules } from "./booking-rules";
import { VisitTypes } from "./visit-types";
import { VisitorRules } from "./visitor-rules";

/** The rules that count at every location. */
export const Settings = () => (
  <>
    <h1 className="text-4xl">Settings</h1>
    <p className="mt-2 max-w-prose text-muted">
      These rules count at every location. How long a pass works, and what it looks like, is under{" "}
      <Link href="/passes" className="text-green underline">
        Passes
      </Link>
      .
    </p>
    <VisitTypes />
    <BookingRules />
    <VisitorRules />
  </>
);
