import type { FieldValues, Path, UseFormSetError } from "react-hook-form";
import { z } from "zod";

import { ApiError } from "@gatepass/api-client";

// Zod would otherwise compile checks at run time, which the content security policy forbids.
z.config({ jitless: true });

export { z };

/** A required line of text. The server has the last word on everything else. */
export const text = (label: string, limit = 120) =>
  z.string().trim().min(1, `Enter ${label}.`).max(limit, `Use up to ${limit} characters.`);

/** Optional text, sent as null when it is empty. */
export const optional = (limit = 120) =>
  z
    .string()
    .trim()
    .max(limit, `Use up to ${limit} characters.`)
    .transform((value) => value || null);

/** Puts what the server found wrong next to its fields. */
export function showProblems<T extends FieldValues>(
  error: unknown,
  fields: readonly Path<T>[],
  setError: UseFormSetError<T>,
) {
  if (!(error instanceof ApiError)) return;
  const wrong = fields.filter((field) => error.fields[field]);
  wrong.forEach((field, index) =>
    setError(field, { message: error.fields[field] }, { shouldFocus: index === 0 }),
  );
}
