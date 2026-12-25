import { Session } from "@gatepass/api-client";
import { secureTokenStore } from "@gatepass/mobile-ui";

const origin = process.env.EXPO_PUBLIC_API_ORIGIN ?? "http://localhost:8080";

export const session = new Session({
  baseUrl: `${origin}/api/v1`,
  clientType: "employee_mobile",
  store: secureTokenStore,
});
