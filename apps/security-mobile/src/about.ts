import { apiAddress } from "@gatepass/mobile-ui";

import app from "../app.json";

/** What this app is, and where its API is. */
export const about = {
  baseUrl: apiAddress(process.env.EXPO_PUBLIC_API_ORIGIN),
  clientType: "security_mobile" as const,
  version: app.expo.version,
};
