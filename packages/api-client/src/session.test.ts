import { beforeEach, expect, test, vi } from "vitest";

import { ApiError, Session, unwrap, type ClientType, type TokenStore } from "./index";

const credentials = { tenant: "demo", identifier: "a@demo.example", password: "secret" };

/** A stand-in for the API that rotates refresh tokens as the real one does. */
class Server {
  refreshes = 0;
  sessions = 0;
  current = "";
  accepted = new Set<string>();
  next: "none" | "mfa_verify" = "none";
  lifetime = 600_000;
  down = false;
  refreshStatus = 200;
  requests: Request[] = [];

  fetch = async (input: RequestInfo | URL): Promise<Response> => {
    const request = input as Request;
    this.requests.push(request);
    await Promise.resolve();
    if (this.down) throw new TypeError("network");
    const path = new URL(request.url).pathname.replace("/api/v1", "");
    if (path === "/auth/login") return this.issue(this.next);
    if (path === "/auth/refresh") {
      this.refreshes++;
      if (this.refreshStatus !== 200) return this.fail(this.refreshStatus);
      const { refresh_token } = (await request.json()) as { refresh_token: string };
      return refresh_token === this.current ? this.issue("none") : this.fail(401);
    }
    const token = request.headers.get("Authorization")?.replace("Bearer ", "") ?? "";
    if (!this.accepted.has(token)) return this.fail(401);
    if (path === "/auth/mfa/verify") return this.issue("none");
    if (path === "/auth/logout") return new Response(null, { status: 204 });
    return Response.json({ items: [] });
  };

  issue(next: string) {
    const n = ++this.sessions;
    this.accepted.add(`access-${n}`);
    this.current = `refresh-${n}`;
    return Response.json({
      access_token: `access-${n}`,
      token_type: "Bearer",
      expires_at: new Date(Date.now() + this.lifetime).toISOString(),
      next,
      ...(next === "none" && { refresh_token: this.current }),
    });
  }

  fail(status: number) {
    const error = { code: "UNAUTHENTICATED", message: "Sign in again.", request_id: "req_1" };
    return Response.json({ error }, { status });
  }
}

function memoryStore(value: string | null = null): TokenStore & { value: string | null } {
  return {
    value,
    async get() {
      return this.value;
    },
    async set(token) {
      this.value = token;
    },
    async clear() {
      this.value = null;
    },
  };
}

let server: Server;
let store: ReturnType<typeof memoryStore>;
const open = (clientType: ClientType = "employee_mobile") =>
  new Session({ baseUrl: "http://api.test/api/v1", clientType, store, fetch: server.fetch });
const list = (session: Session) => unwrap(session.api.GET("/auth/sessions"));

beforeEach(() => {
  server = new Server();
  store = memoryStore();
});

test("restores nothing when no token is stored", async () => {
  const session = open();
  await session.restore();
  expect(session.status).toBe("signed_out");
  expect(server.requests).toHaveLength(0);
});

test("restores a stored session and stores the new token", async () => {
  await open().signIn(credentials);
  const session = open();
  await session.restore();
  expect(session.status).toBe("signed_in");
  expect(store.value).toBe(server.current);
});

test("asks for a code before the session counts as signed in", async () => {
  server.next = "mfa_verify";
  const session = open();
  await session.signIn(credentials);
  expect(session.status).toBe("mfa_verify");
  expect(store.value).toBeNull();
  await session.verifyCode("123456");
  expect(session.status).toBe("signed_in");
  expect(store.value).not.toBeNull();
});

test("renews once for many requests at the same time", async () => {
  server.lifetime = 1_000;
  const session = open();
  await session.signIn(credentials);
  server.lifetime = 600_000;
  await Promise.all(Array.from({ length: 5 }, () => list(session)));
  expect(server.refreshes).toBe(1);
});

test("renews and repeats a request that was refused, with its body", async () => {
  const session = open();
  await session.signIn(credentials);
  server.accepted.clear();
  await Promise.all([
    list(session),
    unwrap(session.api.POST("/admin/roles", { body: { name: "x", permissions: ["gate.scan"] } })),
  ]);
  expect(server.refreshes).toBe(1);
  expect(session.status).toBe("signed_in");
  await expect(server.requests.at(-1)!.json()).resolves.toMatchObject({ name: "x" });
});

test("signs out when the session has ended on the server", async () => {
  const session = open();
  await session.signIn(credentials);
  server.accepted.clear();
  server.refreshStatus = 401;
  await expect(list(session)).rejects.toMatchObject({ status: 401 });
  expect(session.status).toBe("signed_out");
  expect(store.value).toBeNull();
});

test.each([
  ["the network is down", () => (server.down = true)],
  ["the server fails", () => (server.refreshStatus = 503)],
])("keeps the session when %s", async (_, breakIt) => {
  await open().signIn(credentials);
  const token = store.value;
  breakIt();
  const session = open();
  await session.restore();
  expect(session.status).toBe("offline");
  expect(store.value).toBe(token);
  server.down = false;
  server.refreshStatus = 200;
  await session.restore();
  expect(session.status).toBe("signed_in");
});

test("says which app it is, and stops when the server finds it too old", async () => {
  const session = new Session({
    baseUrl: "https://api.example/api/v1",
    clientType: "security_mobile",
    version: "1.4.0",
    store,
    fetch: server.fetch,
  });
  await session.signIn(credentials);
  expect(server.requests.at(-1)!.headers.get("X-GatePass-App")).toBe("security_mobile/1.4.0");
  const token = store.value;
  server.refreshStatus = 426;
  await session.restore();
  expect(session.status).toBe("outdated");
  expect(store.value).toBe(token);
});

test("signs out on this device even when the server cannot be told", async () => {
  const session = open();
  await session.signIn(credentials);
  server.down = true;
  await session.signOut();
  expect(session.status).toBe("signed_out");
  expect(store.value).toBeNull();
});

test("a renewal that finishes after signing out does not sign in again", async () => {
  await open().signIn(credentials);
  const session = open();
  const restoring = session.restore();
  await session.signOut();
  await restoring;
  expect(session.status).toBe("signed_out");
  expect(store.value).toBeNull();
});

test("tells subscribers about changes", async () => {
  const session = open();
  const listener = vi.fn();
  const stop = session.subscribe(listener);
  await session.signIn(credentials);
  expect(listener).toHaveBeenCalledTimes(1);
  stop();
  await session.signOut();
  expect(listener).toHaveBeenCalledTimes(1);
});

test("reports errors in one shape", async () => {
  const session = open();
  server.down = true;
  await expect(session.signIn(credentials)).rejects.toMatchObject({ code: "UNREACHABLE" });
  const gateway = Promise.resolve({ error: "<html>", response: new Response("", { status: 502 }) });
  await expect(unwrap(gateway)).rejects.toMatchObject({ code: "UNEXPECTED_RESPONSE" });
  await expect(unwrap(gateway)).rejects.toBeInstanceOf(ApiError);
});

test("shows the credential of a registered device at sign-in, and keeps it after signing out", async () => {
  const deviceStore = memoryStore("device");
  const session = new Session({
    baseUrl: "http://api.test/api/v1",
    clientType: "security_mobile",
    store: memoryStore(),
    deviceStore,
    fetch: server.fetch,
  });
  await session.signIn(credentials);
  expect(await server.requests[0]!.clone().json()).toMatchObject({ device_token: "device" });
  await session.signOut();
  expect(deviceStore.value).toBe("device");
});
