/** Where the API is. A build for the stores must name it: a phone has no server of its own. */
export function apiAddress(origin = __DEV__ ? "http://localhost:8080" : undefined) {
  if (origin === undefined) throw new Error("This build does not set EXPO_PUBLIC_API_ORIGIN");
  return `${origin}/api/v1`;
}
