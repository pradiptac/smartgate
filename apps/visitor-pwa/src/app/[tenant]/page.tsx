import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { cache } from "react";

import { createPublicClient } from "@gatepass/api-client";
import { PassCard } from "@gatepass/web-ui";
import { apiOrigin } from "@gatepass/web-ui/proxy";

import { ContactVerification } from "@/components/contact-verification";

type Props = PageProps<"/[tenant]">;

const loadTenant = cache(async (slug: string) => {
  const { data, response } = await createPublicClient(`${apiOrigin()}/api/v1`).GET(
    "/public/{tenantSlug}/config",
    { params: { path: { tenantSlug: slug } }, cache: "no-store" },
  );
  if (response.status === 404) notFound();
  if (!data) throw new Error(`reading the visitor page settings failed: ${response.status}`);
  return data;
});

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const tenant = await loadTenant((await params).tenant);
  return { title: `Visit ${tenant.name}` };
}

export default async function VisitorPage({ params }: Props) {
  const tenant = await loadTenant((await params).tenant);
  if (!tenant.booking_enabled) {
    return (
      <PassCard
        issuer={tenant.name}
        title="Visits are by invitation"
        strapColor={tenant.brand_color}
      >
        <p>Ask the person you want to meet to invite you.</p>
      </PassCard>
    );
  }
  return <ContactVerification tenant={tenant} />;
}
