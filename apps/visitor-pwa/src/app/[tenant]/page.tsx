import type { Metadata } from "next";

import { PassCard } from "@gatepass/web-ui";

import { BookVisit } from "@/components/book-visit";
import { loadTenant } from "@/components/tenant";

type Props = PageProps<"/[tenant]">;

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const tenant = await loadTenant((await params).tenant);
  return { title: `Visit ${tenant.name}`, manifest: `/${tenant.slug}/manifest.webmanifest` };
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
  return <BookVisit tenant={tenant} />;
}
