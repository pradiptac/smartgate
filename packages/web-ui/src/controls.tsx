"use client";

import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
} from "react";

import { ApiError } from "@gatepass/api-client";
import { useWords } from "@gatepass/language/react";

const button = {
  primary: "bg-green text-card hover:bg-green-dark",
  quiet: "border border-line bg-card text-ink hover:border-ink",
};

const shape = "min-h-11 rounded-lg px-5 font-semibold";

/** The look of a button, for links. */
export const buttonLook = (look: keyof typeof button = "primary") =>
  `inline-flex items-center ${shape} ${button[look]}`;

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
      className={`${shape} aria-disabled:opacity-60 ${button[look]} ${className}`}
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
  const { tell } = useWords();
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
        className="mt-1.5 block min-h-11 w-full rounded-lg border border-muted bg-card px-3 text-base file:my-1.5 file:-ml-1 file:mr-3 file:rounded-md file:border file:border-line file:bg-concrete file:px-3 file:py-0.5 aria-invalid:border-danger"
      />
      {problem && (
        <p id={`${id}-problem`} className="mt-1 text-sm text-danger">
          {tell(problem)}
        </p>
      )}
    </div>
  );
}

/** A field for text of several lines. */
export function TextArea({
  label,
  hint,
  problem,
  ...props
}: ComponentProps<"textarea"> & { label: string; hint?: ReactNode; problem?: string }) {
  const id = useId();
  const { tell } = useWords();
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
      <textarea
        rows={6}
        {...props}
        id={id}
        aria-invalid={problem ? true : undefined}
        aria-describedby={
          [hint && `${id}-hint`, problem && `${id}-problem`].filter(Boolean).join(" ") || undefined
        }
        className="mt-1.5 block w-full rounded-lg border border-muted bg-card px-3 py-2 text-base aria-invalid:border-danger"
      />
      {problem && (
        <p id={`${id}-problem`} className="mt-1 text-sm text-danger">
          {tell(problem)}
        </p>
      )}
    </div>
  );
}

/** A search field that waits for a pause in the typing. */
export function SearchField({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
}) {
  const [text, setText] = useState(value);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => {
    if (text.trim() === value) return;
    timer.current = setTimeout(() => onChange(text.trim()), 250);
    return () => clearTimeout(timer.current);
  }, [text, value, onChange]);
  // Whoever opens a result leaves the field first. A search that changes the address after that
  // would stop the page from opening.
  const searchNow = () => {
    clearTimeout(timer.current);
    if (text.trim() !== value) onChange(text.trim());
  };
  return (
    <Field
      label={label}
      type="search"
      value={text}
      onChange={(event) => setText(event.target.value)}
      onBlur={searchNow}
    />
  );
}

export function Select({
  label,
  hint,
  problem,
  ...props
}: ComponentProps<"select"> & { label: string; hint?: ReactNode; problem?: string }) {
  const id = useId();
  const { tell } = useWords();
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
      <select
        {...props}
        id={id}
        aria-invalid={problem ? true : undefined}
        aria-describedby={
          [hint && `${id}-hint`, problem && `${id}-problem`].filter(Boolean).join(" ") || undefined
        }
        className="mt-1.5 block min-h-11 w-full rounded-lg border border-muted bg-card px-2.5 text-base aria-invalid:border-danger"
      />
      {problem && (
        <p id={`${id}-problem`} className="mt-1 text-sm text-danger">
          {tell(problem)}
        </p>
      )}
    </div>
  );
}

export function Checkbox({
  label,
  hint,
  ...props
}: ComponentProps<"input"> & { label: ReactNode; hint?: ReactNode }) {
  const id = useId();
  return (
    <div className="flex gap-3">
      <input
        {...props}
        type="checkbox"
        id={id}
        aria-describedby={hint ? `${id}-hint` : undefined}
        className="my-2.5 size-6 shrink-0 accent-green"
      />
      <div className="py-2.5">
        <label htmlFor={id}>{label}</label>
        {hint && (
          <p id={`${id}-hint`} className="text-sm text-muted">
            {hint}
          </p>
        )}
      </div>
    </div>
  );
}

/** A window over the page. Mount it to open it; Escape closes it. */
export function Dialog({
  title,
  wide = false,
  onClose,
  children,
}: {
  title: string;
  wide?: boolean;
  onClose: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const id = useId();
  // A layout effect ends while the dialog is still on the page. Only then does closing give
  // the focus back to the button that opened it.
  useLayoutEffect(() => {
    const dialog = ref.current;
    dialog?.showModal();
    return () => dialog?.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      className={`m-auto w-full ${wide ? "max-w-4xl" : "max-w-lg"} rounded-2xl border border-line bg-card p-6 text-ink backdrop:bg-ink/60 sm:p-8`}
    >
      <h2 id={id} className="text-2xl">
        {title}
      </h2>
      <div className="mt-5">{children}</div>
    </dialog>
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
  const { t, tell } = useWords();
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
      <p>{known ? tell(known.message) : t("Something went wrong. Try again in a minute.")}</p>
      {known && known.status >= 500 && known.requestId && (
        <p className="mt-1 text-sm">
          {t("If it keeps happening, tell support this code: {code}", { code: known.requestId })}
        </p>
      )}
    </div>
  );
}
