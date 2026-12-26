import type { Metadata } from "next";

import { PassCard } from "@gatepass/web-ui";

import { BookVisit } from "@/components/book-visit";
import { serverWords } from "@/components/language";
import { loadTenant } from "@/components/tenant";

type Props = PageProps<"/[tenant]">;

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const tenant = await loadTenant((await params).tenant);
  const { t } = await serverWords();
  return {
    title: t("Visit {organization}", { organization: tenant.name }),
    manifest: `/${tenant.slug}/manifest.webmanifest`,
  };
}

export default async function VisitorPage({ params }: Props) {
  const tenant = await loadTenant((await params).tenant);
  if (!tenant.booking_enabled) {
    const { t } = await serverWords();
    return (
      <PassCard
        issuer={tenant.name}
        title={t("Visits are by invitation")}
        strapColor={tenant.brand_color}
      >
        <p>{t("Ask the person you want to meet to invite you.")}</p>
      </PassCard>
    );
  }
  return <BookVisit tenant={tenant} />;
}
