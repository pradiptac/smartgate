import createClient, { type Client } from "openapi-fetch";

import { ApiError, unreachable, unwrap } from "./errors";
import type { components, paths } from "./schema";

type Tokens = components["schemas"]["Session"];
export type ClientType = "web" | "employee_mobile" | "security_mobile";

/**
 * - `restoring`: finding out whether an earlier session is still good
 * - `offline`: the server could not be reached to find out
 * - `outdated`: the server turned this version of the app away; the session is kept
 * - `mfa_verify`, `mfa_enroll`: the password or the company account was right; a code is still needed
 */
export type SessionStatus =
  "restoring" | "offline" | "outdated" | "signed_out" | "mfa_verify" | "mfa_enroll" | "signed_in";

/** Where a mobile app keeps a credential. Browsers keep theirs in HttpOnly cookies. */
export interface TokenStore {
  get(): Promise<string | null>;
  set(token: string): Promise<void>;
  clear(): Promise<void>;
}

export interface SessionOptions {
  /** Including /api/v1. */
  baseUrl: string;
  clientType: ClientType;
  /** Of a mobile app, such as 1.4.0. */
  version?: string;
  /** For the refresh token. */
  store?: TokenStore;
  /** For the credential of a registered device. It outlives the people who sign in. */
  deviceStore?: TokenStore;
  fetch?: typeof fetch;
}

export interface Credentials {
  tenant: string;
  identifier: string;
  password: string;
}

/** Renew this long before the token ends, so that requests do not fail on the way. */
const RENEW_EARLY_MS = 30_000;

/**
 * A signed-in person. Holds the access token in memory only, renews it when needed and
 * tells subscribers when the status changes.
 */
export class Session {
  /** Calls through this client carry the access token. */
  readonly api: Client<paths>;
  readonly #open: Client<paths>;
  readonly #options: SessionOptions;
  readonly #fetch: (request: Request) => Promise<Response>;
  readonly #listeners = new Set<() => void>();
  #status: SessionStatus = "restoring";
  #tokens: Tokens | undefined;
  #refreshToken: string | null = null;
  #renewing: Promise<void> | undefined;
  /** Changes with every sign-in and sign-out, so that a late answer is ignored. */
  #generation = 0;

  constructor(options: SessionOptions) {
    this.#options = options;
    const send = options.fetch ?? ((...args) => globalThis.fetch(...args));
    const { baseUrl, clientType, version } = options;
    this.#fetch = async (request) => {
      if (version) request.headers.set("X-GatePass-App", `${clientType}/${version}`);
      const response = await send(request);
      if (response.status === 426) this.#setStatus("outdated");
      return response;
    };
    this.#open = createClient<paths>({ baseUrl, fetch: this.#fetch });
    this.api = createClient<paths>({ baseUrl, fetch: (request) => this.#authorized(request) });
  }

  get status(): SessionStatus {
    return this.#status;
  }

  subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  getStatus = (): SessionStatus => this.#status;

  /** Continues an earlier session, if there is one. Call once when the app starts. */
  async restore(): Promise<void> {
    this.#setStatus("restoring");
    if (this.#options.store) {
      const generation = this.#generation;
      const token = await this.#options.store.get().catch(() => null);
      if (generation !== this.#generation) return;
      this.#refreshToken = token;
      if (!this.#refreshToken) return this.#setStatus("signed_out");
    }
    await this.#renew().catch(() => undefined);
  }

  async signIn(credentials: Credentials): Promise<void> {
    const device_token = await this.#options.deviceStore?.get().catch(() => null);
    const body = {
      ...credentials,
      client_type: this.#options.clientType,
      ...(device_token && { device_token }),
    };
    await this.#accept(await unwrap(this.#open.POST("/auth/login", { body })));
  }

  /** Where the browser goes to sign in with a company account. Only for web apps. */
  async startCompanySignIn(tenant: string, app: "admin" | "reception"): Promise<string> {
    const { url } = await unwrap(this.#open.POST("/auth/company/start", { body: { tenant, app } }));
    return url;
  }

  /** Signs in with what the provider added to the address when it sent the browser back. */
  finishCompanySignIn(state: string, code: string): Promise<void> {
    // A renewal in another tab must not replace the new cookie.
    return this.#exclusive(async () =>
      this.#accept(
        await unwrap(
          this.#open.POST("/auth/company/finish", {
            params: { header: { "X-GatePass-Client": "web" } },
            body: { state, code },
          }),
        ),
      ),
    );
  }

  /** Starts two-step verification. It is on once a code from the secret is verified. */
  enroll() {
    return unwrap(this.api.POST("/auth/mfa/enroll"));
  }

  async verifyCode(code: string): Promise<void> {
    await this.#accept(await unwrap(this.api.POST("/auth/mfa/verify", { body: { code } })));
  }

  /** Signs out here even when the server cannot be told. */
  async signOut(): Promise<void> {
    if (this.#tokens) await unwrap(this.api.POST("/auth/logout")).catch(() => undefined);
    await this.#end();
  }

  async #accept(tokens: Tokens): Promise<void> {
    this.#generation++;
    this.#tokens = tokens;
    if (tokens.refresh_token) {
      this.#refreshToken = tokens.refresh_token;
      // If saving fails, the session still works until the app closes.
      await this.#options.store?.set(tokens.refresh_token).catch(() => undefined);
    }
    this.#setStatus(tokens.next === "none" ? "signed_in" : tokens.next);
  }

  async #end(): Promise<void> {
    this.#generation++;
    this.#tokens = undefined;
    this.#refreshToken = null;
    await this.#options.store?.clear().catch(() => undefined);
    this.#setStatus("signed_out");
  }

  #setStatus(status: SessionStatus): void {
    if (this.#status === status) return;
    this.#status = status;
    this.#listeners.forEach((listener) => listener());
  }

  /** One renewal at a time: a refresh token works once. */
  #renew(): Promise<void> {
    this.#renewing ??= this.#exclusive(() => this.#exchange()).finally(() => {
      this.#renewing = undefined;
    });
    return this.#renewing;
  }

  /** Tabs share the cookie, so they take turns as well. */
  #exclusive(work: () => Promise<void>): Promise<void> {
    if (this.#options.clientType !== "web" || !globalThis.navigator?.locks) return work();
    return navigator.locks.request("gatepass-session", work);
  }

  async #exchange(): Promise<void> {
    const generation = this.#generation;
    const call =
      this.#options.clientType === "web"
        ? this.#open.POST("/auth/refresh", {
            params: { header: { "X-GatePass-Client": "web" } },
          })
        : this.#open.POST("/auth/refresh", { body: { refresh_token: this.#refreshToken ?? "" } });
    try {
      const tokens = await unwrap(call);
      if (generation === this.#generation) await this.#accept(tokens);
    } catch (error) {
      if (generation !== this.#generation) return;
      if (error instanceof ApiError && error.status === 401) await this.#end();
      // Any other failure says nothing about the session, so it is kept.
      else if (this.#status === "restoring") this.#setStatus("offline");
      throw error;
    }
  }

  async #authorized(request: Request): Promise<Response> {
    const renewable = this.#status === "signed_in";
    if (renewable && Date.parse(this.#tokens!.expires_at) - Date.now() < RENEW_EARLY_MS) {
      await this.#renew();
    }
    const used = this.#tokens?.access_token;
    const retry = renewable ? request.clone() : undefined;
    const response = await this.#send(request, used);
    if (response.status !== 401) return response;
    if (!retry) {
      // Codes must be entered soon after the password.
      if (used) await this.#end();
      return response;
    }
    // The token was refused early, for example because this device's clock is wrong.
    if (used === this.#tokens?.access_token) await this.#renew();
    if (!this.#tokens) return response;
    return this.#send(retry, this.#tokens.access_token);
  }

  async #send(request: Request, token: string | undefined): Promise<Response> {
    if (token) request.headers.set("Authorization", `Bearer ${token}`);
    return this.#fetch(request).catch(() => {
      throw unreachable();
    });
  }
}
