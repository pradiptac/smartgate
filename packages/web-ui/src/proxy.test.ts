// @vitest-environment node
import { NextRequest } from "next/server";
import { afterEach, expect, test, vi } from "vitest";

import { gatepassProxy } from "./proxy";

afterEach(() => vi.unstubAllEnvs());

const run = (url: string) => gatepassProxy(new NextRequest(url));

test("sends only API calls to the backend", () => {
  vi.stubEnv("GATEPASS_API_ORIGIN", "http://api.internal:8080");
  expect(
    run("https://admin.example/api/v1/admin/users?search=a").headers.get("x-middleware-rewrite"),
  ).toBe("http://api.internal:8080/api/v1/admin/users?search=a");
  for (const path of ["/", "/api/v2/x", "/readyz"]) {
    expect(run(`https://admin.example${path}`).headers.has("x-middleware-rewrite")).toBe(false);
  }
});

test("allows files from the storage only where they are used", () => {
  vi.stubEnv("GATEPASS_STORAGE_ORIGIN", "https://files.example");
  const policy = (files: boolean) =>
    gatepassProxy(new NextRequest("https://reception.example/"), { files }).headers.get(
      "Content-Security-Policy",
    );
  expect(policy(true)).toContain("img-src 'self' data: blob: https://files.example;");
  expect(policy(true)).toContain("connect-src 'self' https://files.example;");
  expect(policy(false)).not.toContain("files.example");
});

test("allows only scripts with this request's nonce", () => {
  const policies = [1, 2].map(() =>
    run("https://admin.example/").headers.get("Content-Security-Policy"),
  );
  expect(policies[0]).toMatch(/script-src 'self' 'nonce-[\w+/=]+' 'strict-dynamic';/);
  expect(policies[0]).toContain("frame-ancestors 'none'");
  expect(policies[0]).not.toBe(policies[1]);
});
