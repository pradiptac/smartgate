"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { LogOut, Menu, MonitorSmartphone, X } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState, type ReactNode } from "react";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

import { Button, Problem } from "./controls";
import { ListState, SectionTitle, PageLoading, Portrait } from "./ui";
import { useAction } from "./use-action";

export function useMe() {
  const { session } = useSession();
  return useQuery({ queryKey: ["me"], queryFn: () => unwrap(session.api.GET("/auth/me")) });
}

/** Whether to offer an action. The server decides again when it is used. */
export function useCan() {
  const me = useMe();
  return (permission: string) => me.data?.permissions.includes(permission) ?? false;
}

const devices = {
  web: "Browser",
  employee_mobile: "Employee app",
  security_mobile: "Security app",
};

export interface Destination {
  href: string;
  label: string;
  icon?: ReactNode;
  /** Who may open it: people with this, or with one of these. Everyone if it is left out. */
  permission?: string | string[];
  /** Pages with a group stand together under this heading. */
  group?: string;
  /** Not in the navigation. The permission still counts. */
  unlisted?: boolean;
  /** Stands as a round button in the corner. On a phone it is in the menu like the others. */
  corner?: boolean;
  /** Shows how many notifications are new. */
  counts?: boolean;
}

/** Asks for the newest notifications, if the app has a page for them. */
function useNews(wanted: boolean) {
  const { session } = useSession();
  const news = useQuery({
    queryKey: ["unread"],
    queryFn: () => unwrap(session.api.GET("/employee/notifications")),
    refetchInterval: 20_000,
    enabled: wanted,
  });
  const alert = news.data?.items.find(({ type }) => type === "emergency" || type === "all_clear");
  return {
    unread: news.data?.unread ?? 0,
    // An alarm stays in sight until somebody has opened the page about it.
    alarm: alert?.type === "emergency" && !alert.read_at ? alert : undefined,
  };
}

/** The page whose address is the longest that leads to this one. */
export const pageAt = (pages: Destination[], pathname: string) =>
  pages
    .filter(({ href }) => pathname === href || (href !== "/" && pathname.startsWith(`${href}/`)))
    .sort((a, b) => b.href.length - a.href.length)[0];

const round =
  "flex size-11 items-center justify-center rounded-full border border-line hover:border-edge hover:bg-page aria-[current=page]:border-ink aria-disabled:opacity-60 [&>svg]:size-5";

/** The frame around every page, and the page itself. */
export function StaffPage({
  app,
  pages = [],
  children,
}: {
  app: string;
  pages?: Destination[];
  children: ReactNode;
}) {
  const { session } = useSession();
  const me = useMe();
  const can = useCan();
  const pathname = usePathname();
  const signOut = useAction(() => session.signOut());
  const [menu, setMenu] = useState(false);
  const inbox = pages.find(({ counts }) => counts);
  const { unread, alarm } = useNews(Boolean(inbox));
  const mayOpen = ({ permission }: Destination) =>
    !permission || [permission].flat().some((one) => can(one));
  const listed = pages.filter((page) => !page.unlisted && mayOpen(page));
  const page = pageAt(pages, pathname);
  const here = pageAt(listed, pathname);
  // The tabs along the top: one for each page on its own, and one for each group of pages.
  const tabs = listed
    .filter(({ corner }) => !corner)
    .map((one) => (one.group ? listed.filter(({ group }) => group === one.group) : [one]))
    .filter(([first], i, all) => all.findIndex(([other]) => other === first) === i)
    .map((pages) => ({
      href: pages[0]!.href,
      label: pages.length > 1 ? pages[0]!.group : pages[0]!.label,
      pages,
      open: Boolean(here && pages.includes(here)),
    }));
  const beside = tabs.find(({ open }) => open)?.pages ?? [];
  const news = unread > 0 && (
    <span className="rounded-full bg-danger px-1.5 text-xs font-semibold text-card tabular-nums">
      {unread}
      <span className="sr-only"> new</span>
    </span>
  );
  const link = ({ href, label, icon, counts }: Destination) => (
    <Link
      href={href}
      onClick={() => setMenu(false)}
      aria-current={href === here?.href ? "page" : undefined}
      className="flex min-h-11 items-center gap-2.5 rounded-full px-4 hover:bg-accent-soft aria-[current=page]:bg-ink aria-[current=page]:font-medium aria-[current=page]:text-card lg:min-h-10 lg:border lg:border-line lg:bg-card lg:hover:border-edge [&>svg]:size-4.5 [&>svg]:shrink-0"
    >
      {icon}
      {label}
      {counts && news}
    </Link>
  );
  return (
    <div className="min-h-dvh bg-peach lg:p-2.5 print:bg-transparent print:p-0">
      <div className="glowing flex min-h-dvh flex-col overflow-clip lg:min-h-[calc(100dvh-1.25rem)] lg:rounded-3xl print:block print:bg-none">
        <header className="bg-card print:hidden">
          <div className="flex items-center justify-between gap-3 px-4 py-2.5 lg:items-stretch lg:px-8 lg:py-0">
            <div className="flex min-w-0 items-center gap-3 lg:max-w-56 lg:py-4">
              <span
                aria-hidden
                className="flex size-10 shrink-0 items-start justify-center rounded-xl bg-ink"
              >
                <span className="h-5 w-2 rounded-b-sm bg-strap" />
              </span>
              <p className="min-w-0 leading-tight">
                <span className="block truncate font-medium">
                  {me.data ? me.data.tenant.name : "GatePass"}
                </span>
                <span className="block text-sm text-muted">{app}</span>
              </p>
            </div>
            <nav aria-label="Main" className="hidden min-w-0 lg:block">
              <ul className="flex h-full items-end">
                {tabs.map(({ href, label, open, pages }) => (
                  <li key={href} className="h-full pt-2.5">
                    <Link
                      href={href}
                      aria-current={open ? (pages.length > 1 ? "true" : "page") : undefined}
                      className={`flex h-full items-center rounded-t-3xl px-3.5 whitespace-nowrap xl:px-6 ${open ? "tab-open font-medium" : "text-muted hover:text-ink"}`}
                    >
                      {label}
                    </Link>
                  </li>
                ))}
              </ul>
            </nav>
            <div className="flex shrink-0 items-center gap-2">
              {listed
                .filter(({ corner }) => corner)
                .map(({ href, label, icon, counts }) => (
                  <Link
                    key={href}
                    href={href}
                    title={label}
                    aria-current={href === here?.href ? "page" : undefined}
                    className={`${round} relative max-lg:hidden`}
                  >
                    {counts || !me.data ? (
                      icon
                    ) : (
                      <Portrait
                        visitor={{ full_name: me.data.display_name }}
                        round
                        className="size-full text-sm"
                      />
                    )}
                    <span className="sr-only">{label}</span>
                    {counts && <span className="absolute -top-1 -right-1 flex">{news}</span>}
                  </Link>
                ))}
              <button
                type="button"
                title="Sign out"
                aria-disabled={signOut.busy || undefined}
                onClick={() => void (signOut.busy || signOut.run())}
                className={round}
              >
                <LogOut aria-hidden />
                <span className="sr-only">Sign out</span>
              </button>
              {listed.length > 0 && (
                <Button
                  look="quiet"
                  className="px-4 lg:hidden"
                  aria-expanded={menu}
                  aria-controls="main-navigation"
                  onClick={() => setMenu(!menu)}
                >
                  {menu ? <X aria-hidden /> : <Menu aria-hidden />}
                  Menu
                </Button>
              )}
            </div>
          </div>
          <nav
            id="main-navigation"
            aria-label="Main"
            className={`${menu ? "block" : "hidden"} border-t border-line px-3 pt-3 pb-5 lg:hidden`}
          >
            {[...new Set(listed.map(({ group }) => group))].map((group) => (
              <div key={group ?? ""} className="mb-3">
                {group && (
                  <p id={`group-${group}`} className="px-4 pt-1 pb-1 text-sm text-muted">
                    {group}
                  </p>
                )}
                <ul aria-labelledby={group && `group-${group}`} className="grid gap-0.5">
                  {listed
                    .filter((one) => one.group === group)
                    .map((one) => (
                      <li key={one.href}>{link(one)}</li>
                    ))}
                </ul>
              </div>
            ))}
          </nav>
        </header>
        {inbox && alarm && pathname !== inbox.href && (
          <div
            role="alert"
            className="mx-4 mt-4 rounded-2xl bg-danger px-5 py-3 text-card sm:mx-8 lg:mt-6 print:hidden"
          >
            <p>
              <strong>{alarm.title}.</strong> {alarm.body}{" "}
              <Link
                href={inbox.href}
                className="font-semibold underline underline-offset-4 focus-visible:outline-card"
              >
                Open notifications
              </Link>
            </p>
          </div>
        )}
        {beside.length > 1 && (
          <nav aria-label={here?.group} className="hidden pt-6 lg:block print:hidden">
            <ul className="mx-auto flex max-w-6xl flex-wrap gap-2 px-8">
              {beside.map((one) => (
                <li key={one.href}>{link(one)}</li>
              ))}
            </ul>
          </nav>
        )}
        <main className="mx-auto w-full max-w-6xl px-4 py-8 sm:px-8 print:p-0 lg:px-8">
          {!page?.permission || (me.data && mayOpen(page)) ? (
            children
          ) : me.data ? (
            <NotAllowed page={page} />
          ) : me.error ? (
            <Problem error={me.error} />
          ) : (
            <PageLoading />
          )}
        </main>
      </div>
    </div>
  );
}

/** For somebody who follows a link to a page that their roles do not open. The server
 * refuses the data in any case. */
const NotAllowed = ({ page }: { page: Destination }) => (
  <>
    <h1 className="text-3xl">You can’t open this page</h1>
    <p className="mt-3 max-w-prose">
      Your roles don’t include “{page.label}”. If you need it, ask an administrator of your
      organization.
    </p>
  </>
);

/** Who is signed in, what they may do, and where else they are signed in. */
export function Account() {
  const me = useMe();
  return (
    <>
      <Problem error={me.error} />
      {me.isPending && <PageLoading>Loading your account</PageLoading>}
      {me.data && (
        <>
          <h1 className="text-3xl">{me.data.display_name}</h1>
          <p className="mt-1 text-lg text-muted">
            {me.data.roles.map((role) => role.name).join(", ") ||
              "No role yet. Ask an administrator."}
          </p>
          <SignedInDevices />
        </>
      )}
    </>
  );
}

function SignedInDevices() {
  const { session } = useSession();
  const queries = useQueryClient();
  const list = useQuery({
    queryKey: ["sessions"],
    queryFn: () => unwrap(session.api.GET("/auth/sessions")),
  });
  const end = useAction(async (id: string) => {
    await unwrap(session.api.DELETE("/auth/sessions/{id}", { params: { path: { id } } }));
    await queries.invalidateQueries({ queryKey: ["sessions"] });
  });
  return (
    <section aria-labelledby="devices" className="mt-10">
      <SectionTitle id="devices" icon={MonitorSmartphone}>
        Where you&apos;re signed in
      </SectionTitle>
      <p className="mt-1 text-muted">
        Sign out anything you don&apos;t recognize, then change your password.
      </p>
      <div className="mt-4">
        <Problem error={list.error ?? end.error} />
      </div>
      <ListState loading={list.isPending && "Loading devices"} />
      <ul className={list.data ? "rows mt-4" : undefined}>
        {list.data?.items.map((item) => (
          <li
            key={item.id}
            className="flex min-h-18 flex-wrap items-center justify-between gap-3 px-4 py-3"
          >
            <div>
              <p className="font-semibold">
                {devices[item.client_type]}
                {item.current && <span className="font-normal text-green"> (this one)</span>}
              </p>
              <p className="text-sm text-muted">
                Last used {new Date(item.last_seen_at).toLocaleString()}
                {item.ip_address && ` from ${item.ip_address}`}
              </p>
            </div>
            {!item.current && (
              <Button look="quiet" busy={end.busy} onClick={() => void end.run(item.id)}>
                Sign out
              </Button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
