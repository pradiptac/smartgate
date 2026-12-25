import { Session } from "@gatepass/api-client";
import { apiAddress, secureDeviceStore, secureTokenStore } from "@gatepass/mobile-ui";

export const session = new Session({
  baseUrl: apiAddress(process.env.EXPO_PUBLIC_API_ORIGIN),
  clientType: "security_mobile",
  store: secureTokenStore,
  deviceStore: secureDeviceStore,
});
