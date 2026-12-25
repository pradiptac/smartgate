"use client";

import { useState, type FormEvent } from "react";

/** Runs one thing at a time and remembers why the last one failed. */
export function useAction<Args extends unknown[]>(work: (...args: Args) => Promise<void>) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  async function run(...args: Args) {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await work(...args);
    } catch (cause) {
      setError(cause instanceof Error ? cause : new Error(String(cause)));
    } finally {
      setBusy(false);
    }
  }
  return { run, busy, error, reset: () => setError(null) };
}

/** The same for a form. `work` gets the trimmed values by field name. */
export function useForm(work: (values: Record<string, string>) => Promise<void>) {
  const action = useAction(work);
  return {
    ...action,
    onSubmit(event: FormEvent<HTMLFormElement>) {
      event.preventDefault();
      const values: Record<string, string> = {};
      for (const [name, value] of new FormData(event.currentTarget)) {
        // Spaces around a password can be part of it.
        if (typeof value === "string") values[name] = name === "password" ? value : value.trim();
      }
      void action.run(values);
    },
  };
}
