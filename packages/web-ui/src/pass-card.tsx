"use client";

import type { PointerEvent, ReactNode } from "react";

/** The light lies where the pointer is. A style on the element is what the page's policy allows. */
const light = ({ currentTarget, clientX }: PointerEvent<HTMLElement>) => {
  const { left, width } = currentTarget.getBoundingClientRect();
  currentTarget.style.setProperty("--light", `${((clientX - left) / width) * 100}%`);
};

/**
 * A visitor pass on its lanyard: the frame around every signed-out page. The strap takes
 * the organization's colour where there is one.
 */
export function PassCard({
  title,
  issuer,
  strapColor,
  steps,
  children,
}: {
  title: string;
  issuer: string;
  strapColor?: string | null;
  /** Stands above the title. */
  steps?: ReactNode;
  children: ReactNode;
}) {
  return (
    <main className="flex min-h-dvh justify-center overflow-x-clip bg-[radial-gradient(var(--color-line)_1.25px,transparent_1.25px)] bg-size-[1.5rem_1.5rem] bg-top px-4 pb-12">
      <div className="hang w-full max-w-md">
        <div aria-hidden className="relative z-10 mx-auto h-28 w-10">
          <div
            className="absolute inset-x-0 -top-40 bottom-0 bg-strap bg-linear-to-r from-ink/15 via-transparent to-ink/15"
            style={strapStyle(strapColor)}
          />
          <div className="absolute -bottom-7 left-1/2 h-9 w-12 -translate-x-1/2 rounded-md bg-ink">
            <div className="mx-auto mt-2 h-1 w-6 rounded-full bg-card/30" />
          </div>
        </div>
        <div
          onPointerMove={light}
          className="laminated rounded-3xl border border-line bg-card px-6 pt-5 pb-8 shadow-[0_24px_48px_-24px_rgb(22_38_43/0.35)] sm:px-9"
        >
          <div
            aria-hidden
            className="mx-auto h-3 w-20 rounded-full border border-line bg-concrete"
          />
          <p className="mt-7 font-semibold text-muted">{issuer}</p>
          <h1 className="mt-1 text-3xl leading-tight">{title}</h1>
          {steps && <div className="mt-4">{steps}</div>}
          <div className="mt-6">{children}</div>
        </div>
      </div>
    </main>
  );
}

function strapStyle(color: string | null | undefined) {
  return color ? { backgroundColor: color } : undefined;
}
