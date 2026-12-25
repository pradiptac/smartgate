import type { ReactNode } from "react";

/**
 * A visitor pass on its lanyard: the frame around every signed-out page. The strap takes
 * the organization's colour where there is one.
 */
export function PassCard({
  title,
  issuer,
  strapColor,
  children,
}: {
  title: string;
  issuer: string;
  strapColor?: string | null;
  children: ReactNode;
}) {
  return (
    <main className="flex min-h-dvh justify-center overflow-x-clip px-4 pb-12">
      <div className="hang w-full max-w-md">
        <div aria-hidden className="relative mx-auto h-28 w-10">
          <div
            className="absolute inset-x-0 -top-40 bottom-0 bg-strap"
            style={strapStyle(strapColor)}
          />
          <div className="absolute -bottom-7 left-1/2 z-10 h-9 w-12 -translate-x-1/2 rounded-md bg-ink" />
        </div>
        <div className="rounded-2xl border border-line bg-card px-6 pt-5 pb-8 sm:px-9">
          <div
            aria-hidden
            className="mx-auto h-3 w-20 rounded-full border border-line bg-concrete"
          />
          <p className="mt-7 text-muted">{issuer}</p>
          <h1 className="mt-1 text-3xl leading-tight">{title}</h1>
          <div className="mt-6">{children}</div>
        </div>
      </div>
    </main>
  );
}

function strapStyle(color: string | null | undefined) {
  return color ? { backgroundColor: color } : undefined;
}
