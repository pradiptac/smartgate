"use client";

/* The shapes follow shadcn/ui and ReUI; see THIRD_PARTY_NOTICES.md. The controls themselves are
 * those of the browser, so that phones show their own lists, calendars and clocks. */

import { ChevronDown, LoaderCircle, Search, TriangleAlert, Upload, X } from "lucide-react";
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
  primary: "bg-ink text-card hover:bg-ink-soft",
  quiet: "border border-line bg-card text-ink hover:border-edge hover:bg-page",
  danger: "bg-danger text-card hover:bg-danger/90",
};

const shape =
  "inline-flex min-h-11 items-center justify-center gap-2 rounded-full px-5 font-medium transition-colors [&>svg]:size-4.5 [&>svg]:shrink-0";

/** The look of a button, for links. */
export const buttonLook = (look: keyof typeof button = "primary") => `${shape} ${button[look]}`;

export function Button({
  look = "primary",
  busy = false,
  className = "",
  children,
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
    >
      {busy && <LoaderCircle aria-hidden className="motion-safe:animate-spin" />}
      {children}
    </button>
  );
}

interface Labels {
  label: string;
  hint?: ReactNode;
  problem?: string;
}

/** What every field has around it, and how the field refers to it. */
function Labelled({
  label,
  hint,
  problem,
  children,
}: Labels & {
  children: (field: {
    id: string;
    "aria-invalid"?: true;
    "aria-describedby"?: string;
  }) => ReactNode;
}) {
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
      <div className="mt-1.5">
        {children({
          id,
          "aria-invalid": problem ? true : undefined,
          "aria-describedby":
            [hint && `${id}-hint`, problem && `${id}-problem`].filter(Boolean).join(" ") ||
            undefined,
        })}
      </div>
      {problem && (
        <p id={`${id}-problem`} className="mt-1.5 flex items-start gap-1.5 text-sm text-danger">
          <TriangleAlert aria-hidden className="mt-0.5 size-4 shrink-0" />
          <span>{tell(problem)}</span>
        </p>
      )}
    </div>
  );
}

const box =
  "block w-full rounded-lg border border-edge bg-card text-base transition-colors hover:border-ink aria-invalid:border-danger aria-invalid:bg-danger-soft/40";

export function Field({ label, hint, problem, ...props }: ComponentProps<"input"> & Labels) {
  return (
    <Labelled {...{ label, hint, problem }}>
      {(field) => <input {...props} {...field} className={`${box} min-h-11 px-3`} />}
    </Labelled>
  );
}

/** Takes a file that is chosen or dropped. */
export function FileField({
  label,
  hint,
  problem,
  onChange,
  ...props
}: Omit<ComponentProps<"input">, "type"> & Labels) {
  const { t } = useWords();
  const [name, setName] = useState<string>();
  return (
    <Labelled {...{ label, hint, problem }}>
      {(field) => (
        <div className="relative flex min-h-24 flex-col items-center justify-center gap-1.5 rounded-lg border border-dashed border-edge bg-page/60 px-4 py-4 text-center transition-colors hover:border-accent hover:bg-accent-soft has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent has-aria-invalid:border-danger">
          <Upload aria-hidden className="size-5 text-accent" />
          <span aria-hidden className="max-w-full text-sm break-words">
            {name ? (
              <span className="font-semibold">{name}</span>
            ) : (
              t("Choose a file or drop it here")
            )}
          </span>
          {/* It lies over the frame, so the browser takes what is dropped. */}
          <input
            {...props}
            {...field}
            type="file"
            onChange={(event) => {
              setName(event.target.files?.[0]?.name);
              onChange?.(event);
            }}
            className="absolute inset-0 size-full cursor-pointer opacity-0"
          />
        </div>
      )}
    </Labelled>
  );
}

/** A field for text of several lines. */
export function TextArea({ label, hint, problem, ...props }: ComponentProps<"textarea"> & Labels) {
  return (
    <Labelled {...{ label, hint, problem }}>
      {(field) => <textarea rows={6} {...props} {...field} className={`${box} px-3 py-2`} />}
    </Labelled>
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
    <Labelled label={label}>
      {(field) => (
        <div className="relative">
          <Search
            aria-hidden
            className="pointer-events-none absolute top-1/2 left-3 size-4.5 -translate-y-1/2 text-muted"
          />
          <input
            {...field}
            type="search"
            value={text}
            onChange={(event) => setText(event.target.value)}
            onBlur={searchNow}
            className={`${box} min-h-11 pr-3 pl-10`}
          />
        </div>
      )}
    </Labelled>
  );
}

export function Select({ label, hint, problem, ...props }: ComponentProps<"select"> & Labels) {
  return (
    <Labelled {...{ label, hint, problem }}>
      {(field) => (
        <div className="relative">
          <select
            {...props}
            {...field}
            className={`${box} min-h-11 appearance-none truncate pr-10 pl-3`}
          />
          <ChevronDown
            aria-hidden
            className="pointer-events-none absolute top-1/2 right-3 size-4.5 -translate-y-1/2 text-muted"
          />
        </div>
      )}
    </Labelled>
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
        className="my-3 size-5 shrink-0 accent-accent"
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
  const { t } = useWords();
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      className={`rising m-auto w-full max-sm:mb-0 max-sm:max-w-full max-sm:rounded-b-none ${wide ? "sm:max-w-4xl" : "sm:max-w-lg"} rounded-2xl border border-line bg-card p-6 text-ink shadow-2xl backdrop:bg-ink/60 sm:p-8`}
    >
      <h2 id={id} className="pr-10 text-xl">
        {title}
      </h2>
      <div className="mt-5">{children}</div>
      {/* The last thing in the window, so that its first field gets the focus. */}
      <button
        type="button"
        aria-label={t("Close this window")}
        onClick={onClose}
        className="absolute top-4 right-4 flex size-11 items-center justify-center rounded-full text-muted border border-line hover:bg-page hover:text-ink sm:top-6 sm:right-6"
      >
        <X aria-hidden className="size-5" />
      </button>
    </dialog>
  );
}

const DIGITS = 6;

/** Six digits from a message or an authenticator app. */
export function CodeField({ label, hint, problem }: Labels) {
  const [code, setCode] = useState("");
  const digits = code.replaceAll(/\D/g, "");
  return (
    <Labelled {...{ label, hint, problem }}>
      {(field) => (
        <div className="group relative w-fit">
          <div aria-hidden className="flex gap-2">
            {Array.from({ length: DIGITS }, (_, i) => (
              <span
                key={i}
                className={`flex h-13 w-10 items-center justify-center rounded-lg border border-edge bg-card text-xl font-semibold tabular-nums sm:w-12 ${
                  i === Math.min(digits.length, DIGITS - 1)
                    ? "group-focus-within:border-accent group-focus-within:outline-3 group-focus-within:outline-accent"
                    : ""
                }`}
              >
                {digits[i]}
              </span>
            ))}
          </div>
          {/* One field, so that a code can be pasted or filled in by the phone. */}
          <input
            {...field}
            name="code"
            required
            autoFocus
            inputMode="numeric"
            autoComplete="one-time-code"
            pattern="[0-9 ]*"
            maxLength={DIGITS + 1}
            value={code}
            onChange={(event) => setCode(event.target.value)}
            className="absolute inset-0 size-full opacity-0"
          />
        </div>
      )}
    </Labelled>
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
      className="flex gap-3 rounded-xl border border-danger/30 bg-danger-soft px-4 py-3"
    >
      <TriangleAlert aria-hidden className="mt-0.5 size-5 shrink-0 text-danger" />
      <div className="min-w-0">
        <p>{known ? tell(known.message) : t("Something went wrong. Try again in a minute.")}</p>
        {known && known.status >= 500 && known.requestId && (
          <p className="mt-1 text-sm">
            {t("If it keeps happening, tell support this code: {code}", { code: known.requestId })}
          </p>
        )}
      </div>
    </div>
  );
}
