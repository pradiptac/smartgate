"use client";

import { useQuery } from "@tanstack/react-query";
import { ChevronRight, ListChecks } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Problem, useCan, useMe, PageLoading, SectionTitle } from "@gatepass/web-ui";
import { Today } from "@gatepass/web-ui/desk";

/** The first page: the day at a glance, or their own visitors for those who only host. */
export function Dashboard() {
  const me = useMe();
  const can = useCan();
  const router = useRouter();
  const overview = can("booking.read") || can("gate.event.read");
  const host = !overview && can("booking.read.own");
  useEffect(() => {
    if (host) router.replace("/hosting");
  }, [host, router]);
  if (me.error) return <Problem error={me.error} />;
  if (!me.data || host) return <PageLoading />;
  return (
    <Today>
      <Tasks />
    </Today>
  );
}

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** What waits for this person. Nothing is shown when nothing waits. */
function Tasks() {
  const { session } = useSession();
  const can = useCan();
  const poll = { refetchInterval: 30_000 };
  const requests = useQuery({
    queryKey: ["visits", "unanswerable-count"],
    enabled: can("booking.approve.override") && can("booking.read"),
    queryFn: () =>
      unwrap(
        session.api.GET("/reception/bookings", { params: { query: { needs_fallback: true } } }),
      ),
    ...poll,
  });
  const documents = useQuery({
    queryKey: ["documents-to-review", "count"],
    enabled: can("visitor.document.review"),
    queryFn: () => unwrap(session.api.GET("/reception/documents/pending")),
    ...poll,
  });
  const devices = useQuery({
    queryKey: ["devices"],
    enabled: can("device.manage"),
    queryFn: () => unwrap(session.api.GET("/gate/devices")),
    ...poll,
  });
  const rules = useQuery({
    queryKey: ["booking-policy"],
    enabled: can("settings.manage"),
    queryFn: () => unwrap(session.api.GET("/admin/booking-policy")),
  });
  const waiting = devices.data?.items.filter((device) => device.status === "pending").length ?? 0;
  const some = (page?: { items: unknown[]; next_cursor: string | null }) =>
    page && page.items.length > 0
      ? { n: page.items.length, more: page.next_cursor ? "At least " : "" }
      : undefined;
  const unanswerable = some(requests.data);
  const review = some(documents.data);
  const tasks = [
    unanswerable && {
      href: "/hosting#unanswerable",
      text: `${unanswerable.more}${count(unanswerable.n, "request has", "requests have")} nobody else to answer`,
    },
    review && {
      href: "/documents",
      text: `${review.more}${count(review.n, "document waits", "documents wait")} for a review`,
    },
    waiting > 0 && {
      href: "/gates/devices",
      text: `${count(waiting, "device waits", "devices wait")} for approval`,
    },
    rules.data?.booking_enabled &&
      !rules.data.privacy_notice && {
        href: "/settings",
        text: "Visitors can book online, but there is no privacy notice for them to read",
      },
  ].filter((task) => !!task);
  if (tasks.length === 0) return null;
  return (
    <section aria-labelledby="tasks" className="mt-10">
      <SectionTitle id="tasks" icon={ListChecks}>
        Waits for you
      </SectionTitle>
      <ul className="rows mt-3">
        {tasks.map(({ href, text }) => (
          <li key={href}>
            <Link
              href={href}
              className="flex min-h-13 items-center justify-between gap-4 px-4 py-2 font-semibold -outline-offset-3 hover:bg-accent-soft/60"
            >
              {text}
              <ChevronRight aria-hidden className="size-5 shrink-0 text-accent" />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
