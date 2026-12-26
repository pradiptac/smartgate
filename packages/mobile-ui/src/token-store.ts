import * as SecureStore from "expo-secure-store";

import type { TokenStore } from "@gatepass/api-client";

// Kept in the Keychain or Keystore, and left out of backups and other devices.
const options = { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY };

const secureStore = (key: string): TokenStore => ({
  get: () => SecureStore.getItemAsync(key, options),
  set: (token) => SecureStore.setItemAsync(key, token, options),
  clear: () => SecureStore.deleteItemAsync(key, options),
});

export const secureTokenStore = secureStore("gatepass.refresh-token");
/** Proves that this is a registered device, whoever signs in on it. */
export const secureDeviceStore = secureStore("gatepass.device-token");

const failureKey = "gatepass.failure";
/** The last failure, until it is reported. Written at once, because the app is about to close. */
export const failureStore = {
  get: () => SecureStore.getItemAsync(failureKey),
  clear: () => SecureStore.deleteItemAsync(failureKey),
  keep: (failure: string) => SecureStore.setItem(failureKey, failure),
};
