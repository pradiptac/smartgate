"use client";

/*
 * The parts that pages are made of. Their shapes follow shadcn/ui (badge, card, empty, skeleton,
 * avatar) and ReUI (stepper, timeline); see THIRD_PARTY_NOTICES.md.
 */

import { ArrowLeft, CircleCheck, Inbox, Info, TriangleAlert, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useLayoutEffect, useRef, useState, type ReactNode } from "react";

import { useWords } from "@gatepass/language/react";

export type Tone = "good" | "wait" | "bad" | "off";

const tones: Record<Tone, string> = {
  good: "bg-sky",
  wait: "bg-sand",
  bad: "bg-rose",
  off: "bg-line",
};

/** A state in a word or two. */
export function Badge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <span
      className={`inline-flex w-fit items-center gap-1.5 rounded-full px-3 py-1 text-sm font-medium text-ink ${tones[tone]}`}
    >
      <span aria-hidden className="size-2 shrink-0 rounded-full bg-ink" />
      <span>{children}</span>
    </span>
  );
}

const notes = {
  good: { look: "border-green/25 bg-green-soft", icon: CircleCheck, color: "text-green" },
  wait: { look: "border-strap/60 bg-strap-soft", icon: TriangleAlert, color: "text-ink" },
  bad: { look: "border-danger/30 bg-danger-soft", icon: TriangleAlert, color: "text-danger" },
  off: { look: "border-line bg-card", icon: Info, color: "text-muted" },
} satisfies Record<Tone, { look: string; icon: LucideIcon; color: string }>;

/** Something to know before going on. */
export function Note({
  tone = "off",
  role,
  className = "",
  children,
}: {
  tone?: Tone;
  role?: "status" | "alert";
  className?: string;
  children: ReactNode;
}) {
  const { look, icon: Icon, color } = notes[tone];
  return (
    <div role={role} className={`flex gap-3 rounded-2xl border px-5 py-3 ${look} ${className}`}>
      <Icon aria-hidden className={`mt-0.5 size-5 shrink-0 ${color}`} />
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}

/** Says that something was saved. It is always on the page, so that screen readers hear it. */
export function Saved({ children }: { children?: ReactNode }) {
  return (
    <p role="status" className="flex items-center gap-2 font-semibold text-green">
      {children && (
        <>
          <CircleCheck aria-hidden className="size-5 shrink-0" />
          <span className="font-normal">{children}</span>
        </>
      )}
    </p>
  );
}

/** What a list says while it loads and when it is empty. */
export function ListState({
  loading,
  empty,
  icon: Icon = Inbox,
  className = "",
  children,
}: {
  loading?: string | false;
  empty?: ReactNode;
  icon?: LucideIcon;
  className?: string;
  /** Anything else to say about the list. */
  children?: ReactNode;
}) {
  return (
    <div role="status" className={className}>
      {loading && (
        <>
          <span className="sr-only">{loading}</span>
          <div aria-hidden className="rows">
            {[0, 1, 2].map((n) => (
              <div key={n} className="flex items-center gap-4 px-4 py-4">
                <Skeleton className="size-10 rounded-full" />
                <div className="grid flex-1 gap-2">
                  <Skeleton className="h-4 w-1/3" />
                  <Skeleton className="h-3 w-1/2" />
                </div>
              </div>
            ))}
          </div>
        </>
      )}
      {empty && (
        <div className="flex flex-col items-center gap-3 rounded-xl border border-dashed border-edge/60 px-6 py-10 text-center">
          <span
            aria-hidden
            className="flex size-11 items-center justify-center rounded-full bg-ink text-card"
          >
            <Icon className="size-5" />
          </span>
          <p className="max-w-md text-balance text-muted">{empty}</p>
        </div>
      )}
      {children && <p className="text-muted">{children}</p>}
    </div>
  );
}

/** Keeps the place of something that is not there yet. */
export const Skeleton = ({ className }: { className: string }) => (
  <div className={`rounded-md bg-line/70 motion-safe:animate-pulse ${className}`} />
);

/** The heading of a part of a page, with its mark. */
export const SectionTitle = ({
  id,
  icon: Icon,
  className = "",
  children,
}: {
  id?: string;
  icon: LucideIcon;
  className?: string;
  children: ReactNode;
}) => (
  <div className={`flex items-center gap-3 ${className}`}>
    <span
      aria-hidden
      className="flex size-11 shrink-0 items-center justify-center rounded-full bg-ink text-card"
    >
      <Icon className="size-5" />
    </span>
    <h2 id={id} className="min-w-0 text-xl">
      {children}
    </h2>
  </div>
);

/** While a whole page loads. */
export function PageLoading({ children = "Loading" }: { children?: string }) {
  return (
    <div role="status">
      <span className="sr-only">{children}</span>
      <div aria-hidden className="grid gap-4">
        <Skeleton className="h-9 w-64 max-w-full" />
        <Skeleton className="h-4 w-96 max-w-full" />
        <Skeleton className="mt-4 h-44 w-full" />
      </div>
    </div>
  );
}

/** Leads to the page above this one. */
export const BackLink = ({ href, children }: { href: string; children: ReactNode }) => (
  <Link
    href={href}
    className="-ml-1 inline-flex min-h-11 items-center gap-1.5 font-semibold text-accent underline-offset-4 hover:underline"
  >
    <ArrowLeft aria-hidden className="size-4.5" />
    {children}
  </Link>
);

/** One of two or three things to choose from, such as "now" and "later". */
export const choice =
  "flex min-h-11 cursor-pointer items-center gap-2 rounded-full border border-edge bg-card px-4 transition-colors hover:border-ink has-checked:border-accent has-checked:bg-accent-soft has-checked:font-semibold has-focus-visible:outline-3 has-focus-visible:outline-accent";

/** Facts about one thing: names on the left, on a phone above. */
export const Facts = ({
  className = "",
  children,
}: {
  className?: string;
  children: ReactNode;
}) => (
  <dl
    className={`grid gap-x-8 sm:grid-cols-[auto_1fr] sm:gap-y-3 [&>dd]:mb-3 sm:[&>dd]:mb-0 [&>dt]:text-muted [&>dd:last-child]:mb-0 ${className}`}
  >
    {children}
  </dl>
);

export function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <>
      <dt>{name}</dt>
      <dd className="min-w-0 break-words">{children}</dd>
    </>
  );
}

/** What happened, in the order in which it happened. */
export const Timeline = ({ children }: { children: ReactNode }) => (
  <ol className="grid">{children}</ol>
);

export function TimelineStep({
  title,
  time,
  children,
}: {
  title: ReactNode;
  time: ReactNode;
  children?: ReactNode;
}) {
  return (
    <li className="relative pb-5 pl-7 before:absolute before:top-3 before:bottom-[-0.375rem] before:left-[5px] before:w-0.5 before:bg-line last:pb-0 last:before:hidden">
      <span
        aria-hidden
        className="absolute top-1.5 left-0 size-3 rounded-full border-3 border-ink bg-lilac"
      />
      <p>{title}</p>
      {children}
      <p className="text-sm text-muted">{time}</p>
    </li>
  );
}

/** How far somebody is in something that takes several steps. */
export function Steps({ at, of }: { at: number; of: number }) {
  const { t } = useWords();
  return (
    <div>
      <div aria-hidden className="flex gap-1.5">
        {Array.from({ length: of }, (_, i) => (
          <span key={i} className={`h-1.5 flex-1 rounded-full ${i < at ? "bg-ink" : "bg-line"}`} />
        ))}
      </div>
      <p className="mt-2 text-sm text-muted">
        {t("Step {number} of {total}", { number: at, total: of })}
      </p>
    </div>
  );
}

/** A photograph, or initials until there is one. The name always stands next to it. */
export function Portrait({
  visitor,
  round = false,
  className,
}: {
  visitor: { full_name: string; photo_url?: string | null };
  /** For the people who work here. Visitors have the shape of the photo on their card. */
  round?: boolean;
  className: string;
}) {
  const shape = round ? "rounded-full" : "rounded-lg";
  if (visitor.photo_url) {
    return (
      // The link is signed and short-lived, so an image optimizer could not use it.
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={visitor.photo_url}
        alt=""
        className={`shrink-0 object-cover ${shape} ${className}`}
      />
    );
  }
  const words = visitor.full_name.split(" ").filter((word) => !/^\d/.test(word));
  const initials = [words[0], words.length > 1 ? words.at(-1) : ""].map((w) => w?.[0] ?? "");
  return (
    <span
      aria-hidden
      className={`flex shrink-0 items-center justify-center bg-lilac font-semibold text-ink ${shape} ${className}`}
    >
      {initials}
    </span>
  );
}

/** A number that runs to its new value, so that the eye catches the change. */
export function CountUp({ value }: { value: number }) {
  // Only while it runs. At rest the number is the value itself.
  const [passing, setPassing] = useState<number>();
  const from = useRef(0);
  useLayoutEffect(() => {
    const start = from.current;
    from.current = value;
    const mayMove = window.matchMedia?.("(prefers-reduced-motion: no-preference)").matches;
    if (!mayMove || start === value) return;
    let frame = 0;
    let began: number | undefined;
    const step = (now: number) => {
      began ??= now;
      const share = Math.min(1, (now - began) / 500);
      const eased = 1 - (1 - share) ** 3;
      setPassing(share < 1 ? Math.round(start + (value - start) * eased) : undefined);
      if (share < 1) frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => {
      cancelAnimationFrame(frame);
      setPassing(undefined);
    };
  }, [value]);
  return <span className="tabular-nums">{passing ?? value}</span>;
}
