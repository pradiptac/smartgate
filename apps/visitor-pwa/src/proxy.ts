import type { NextRequest } from "next/server";

import { gatepassProxy } from "@gatepass/web-ui/proxy";

export const proxy = (request: NextRequest) => gatepassProxy(request, { files: true });

export const config = {
  matcher: ["/((?!_next/static|_next/image|icon.svg|manifest.webmanifest).*)"],
};
