import type { NextRequest } from "next/server";

import { loadTenant } from "@/components/tenant";

import manifest from "../../manifest";

/** Whoever puts the visitor page on their home screen comes back to the same organization. */
export async function GET(
  _: NextRequest,
  { params }: RouteContext<"/[tenant]/manifest.webmanifest">,
) {
  const tenant = await loadTenant((await params).tenant);
  const body = {
    ...manifest(),
    id: `/${tenant.slug}`,
    start_url: `/${tenant.slug}`,
    name: `Visit ${tenant.name}`,
    short_name: tenant.name,
  };
  return Response.json(body, { headers: { "Content-Type": "application/manifest+json" } });
}
