import { Session } from "@gatepass/api-client";
import { secureTokenStore } from "@gatepass/mobile-ui";

import { about } from "./about";

export const session = new Session({
  ...about,
  store: secureTokenStore,
});
