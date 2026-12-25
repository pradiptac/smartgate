import createClient, { type Client } from "openapi-fetch";

import type { components, paths } from "./schema";

export { ApiError, unwrap } from "./errors";
export {
  Session,
  type ClientType,
  type Credentials,
  type SessionStatus,
  type TokenStore,
} from "./session";
export type Schemas = components["schemas"];

/** A client for the endpoints that need no session. */
export function createPublicClient(baseUrl: string): Client<paths> {
  return createClient<paths>({ baseUrl });
}
