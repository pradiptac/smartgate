import { notFound } from "next/navigation";
import { cache } from "react";

import { createPublicClient } from "@gatepass/api-client";
import { apiOrigin } from "@gatepass/web-ui/proxy";

/** What the server says about an organization, read on the server once for each request. */
export const loadTenant = cache(async (slug: string) => {
  const { data, response } = await createPublicClient(`${apiOrigin()}/api/v1`).GET(
    "/public/{tenantSlug}/config",
    { params: { path: { tenantSlug: slug } }, cache: "no-store" },
  );
  if (response.status === 404) notFound();
  if (!data) throw new Error(`reading the visitor page settings failed: ${response.status}`);
  return data;
});
