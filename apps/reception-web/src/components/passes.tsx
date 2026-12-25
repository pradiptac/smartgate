"use client";

import Link from "next/link";

import { IssuedPasses } from "@gatepass/web-ui";

/** Finds a visit by the number on a pass. */
export const Passes = () => (
  <>
    <h1 className="mb-8 text-4xl">Passes</h1>
    <IssuedPasses
      name={(pass) => (
        <Link
          href={`/visits/${pass.booking_id}`}
          className="font-semibold underline-offset-4 after:absolute after:inset-0 hover:underline"
        >
          {pass.full_name}
        </Link>
      )}
    />
  </>
);
