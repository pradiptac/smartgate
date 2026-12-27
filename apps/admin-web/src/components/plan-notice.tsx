"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { useCan, Note } from "@gatepass/web-ui";

import { standing } from "./plan-words";

/** The plan of the organization, for those who may see it. */
export function useSubscription() {
  const { session } = useSession();
  const can = useCan();
  return useQuery({
    queryKey: ["subscription"],
    queryFn: () => unwrap(session.api.GET("/admin/subscription")),
    enabled: can("billing.manage"),
  });
}

/** Tells administrators on every page that the subscription needs them. */
export function PlanNotice() {
  const { data } = useSubscription();
  const pathname = usePathname();
  if (!data || !["grace", "ended"].includes(data.state) || pathname === "/plan") return null;
  return (
    <Note tone="wait" className="mb-8 print:hidden">
      <strong>{standing(data).title}.</strong>{" "}
      <Link href="/plan" className="text-accent underline underline-offset-4">
        See what this means
      </Link>
    </Note>
  );
}
