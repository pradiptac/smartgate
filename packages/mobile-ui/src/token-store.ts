import * as SecureStore from "expo-secure-store";

import type { TokenStore } from "@gatepass/api-client";

const KEY = "gatepass.refresh-token";
// Kept in the Keychain or Keystore, and left out of backups and other devices.
const options = { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY };

export const secureTokenStore: TokenStore = {
  get: () => SecureStore.getItemAsync(KEY, options),
  set: (token) => SecureStore.setItemAsync(KEY, token, options),
  clear: () => SecureStore.deleteItemAsync(KEY, options),
};
