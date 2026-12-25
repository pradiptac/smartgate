"use client";

import { useEffect, useId, useRef, type ComponentProps, type ReactNode } from "react";

import { ApiError } from "@gatepass/api-client";

const button = {
  primary: "bg-green text-card hover:bg-green-dark",
  quiet: "border border-line bg-card text-ink hover:border-ink",
};

export function Button({
  look = "primary",
  busy = false,
  className = "",
  ...props
}: ComponentProps<"button"> & { look?: keyof typeof button; busy?: boolean }) {
  return (
    <button
      type="button"
      {...props}
      // Not `disabled`, which would drop the keyboard focus.
      aria-disabled={busy || undefined}
      onClick={busy ? (event) => event.preventDefault() : props.onClick}
      className={`min-h-11 rounded-lg px-5 font-semibold aria-disabled:opacity-60 ${button[look]} ${className}`}
    />
  );
}

export function Field({
  label,
  hint,
  problem,
  ...props
}: ComponentProps<"input"> & { label: string; hint?: ReactNode; problem?: string }) {
  const id = useId();
  return (
    <div>
      <label htmlFor={id} className="font-semibold">
        {label}
      </label>
      {hint && (
        <p id={`${id}-hint`} className="text-sm text-muted">
          {hint}
        </p>
      )}
      <input
        {...props}
        id={id}
        aria-invalid={problem ? true : undefined}
        aria-describedby={
          [hint && `${id}-hint`, problem && `${id}-problem`].filter(Boolean).join(" ") || undefined
        }
        className="mt-1.5 block min-h-11 w-full rounded-lg border border-muted bg-card px-3 text-base aria-invalid:border-danger"
      />
      {problem && (
        <p id={`${id}-problem`} className="mt-1 text-sm text-danger">
          {problem}
        </p>
      )}
    </div>
  );
}

/** Six digits from a message or an authenticator app. */
export function CodeField(props: { label: string; hint?: ReactNode; problem?: string }) {
  return (
    <Field
      {...props}
      name="code"
      required
      autoFocus
      inputMode="numeric"
      autoComplete="one-time-code"
      pattern="[0-9 ]*"
      maxLength={7}
      style={{ fontVariantNumeric: "tabular-nums", letterSpacing: "0.2em" }}
    />
  );
}

/** Says what went wrong and takes the focus, so that screen readers read it at once. */
export function Problem({ error }: { error: Error | null }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => ref.current?.focus(), [error]);
  if (!error) return null;
  const known = error instanceof ApiError ? error : undefined;
  return (
    <div
      ref={ref}
      role="alert"
      tabIndex={-1}
      className="rounded-lg border-l-4 border-danger bg-danger-soft px-4 py-3"
    >
      <p>{known?.message ?? "Something went wrong. Try again in a minute."}</p>
      {known && known.status >= 500 && known.requestId && (
        <p className="mt-1 text-sm">
          If it keeps happening, tell support this code: {known.requestId}
        </p>
      )}
    </div>
  );
}
