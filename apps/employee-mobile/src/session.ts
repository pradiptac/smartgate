import { Session } from "@gatepass/api-client";
import { apiAddress, secureTokenStore } from "@gatepass/mobile-ui";

export const baseUrl = apiAddress(process.env.EXPO_PUBLIC_API_ORIGIN);

export const session = new Session({
  baseUrl,
  clientType: "employee_mobile",
  store: secureTokenStore,
});
