import type { Metadata } from "next";

import { FollowVisit } from "@/components/follow-visit";
import { serverWords } from "@/components/language";

export async function generateMetadata({
  params,
}: PageProps<"/[tenant]/booking">): Promise<Metadata> {
  const { t } = await serverWords();
  return { title: t("Your visit"), manifest: `/${(await params).tenant}/manifest.webmanifest` };
}

/** The key to the booking is in the fragment of the address, so only the browser sees it. */
export default async function BookingPage({ params }: PageProps<"/[tenant]/booking">) {
  return <FollowVisit tenant={(await params).tenant} />;
}
