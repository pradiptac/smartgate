import type { Metadata } from "next";

import { FollowVisit } from "@/components/follow-visit";

export async function generateMetadata({
  params,
}: PageProps<"/[tenant]/booking">): Promise<Metadata> {
  return { title: "Your visit", manifest: `/${(await params).tenant}/manifest.webmanifest` };
}

/** The key to the booking is in the fragment of the address, so only the browser sees it. */
export default async function BookingPage({ params }: PageProps<"/[tenant]/booking">) {
  return <FollowVisit tenant={(await params).tenant} />;
}
