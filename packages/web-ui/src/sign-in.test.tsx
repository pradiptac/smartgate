import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { Account } from "./account";
import { CompanySignIn, SetPassword } from "./sign-in";
import { StaffApp } from "./staff-app";

type Answer = { status?: number; body?: unknown };
let answers: Record<string, Answer | Answer[]>;
let calls: { path: string; body: string }[];

const session = (next: string) => ({
  body: {
    access_token: "token",
    token_type: "Bearer",
    expires_at: new Date(Date.now() + 600_000).toISOString(),
    next,
  },
});
const failure = (status: number, code: string, message: string) => ({
  status,
  body: { error: { code, message, request_id: "req_1" } },
});

beforeEach(() => {
  calls = [];
  answers = {
    "/auth/refresh": failure(401, "UNAUTHENTICATED", "Sign in again."),
    "/auth/sessions": { body: { items: [] } },
    "/auth/me": {
      body: {
        display_name: "Asha Menon",
        tenant: { name: "Demo Works" },
        roles: [{ name: "Reception" }],
      },
    },
  };
  // jsdom has no base URL for Request, which every browser has.
  const NativeRequest = globalThis.Request;
  vi.stubGlobal(
    "Request",
    class extends NativeRequest {
      constructor(input: RequestInfo | URL, init?: RequestInit) {
        super(typeof input === "string" ? new URL(input, "http://localhost") : input, init);
      }
    },
  );
  vi.stubGlobal("fetch", async (request: Request) => {
    const path = new URL(request.url).pathname.replace("/api/v1", "");
    calls.push({ path, body: await request.clone().text() });
    const answer = answers[path];
    const { status = 200, body } = (Array.isArray(answer) ? answer.shift() : answer) ?? {
      status: 500,
    };
    return status === 204 ? new Response(null, { status }) : Response.json(body ?? {}, { status });
  });
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
});

const app = () =>
  render(
    <StaffApp app="Reception">
      <Account />
    </StaffApp>,
  );

async function enterPassword() {
  await userEvent.type(await screen.findByLabelText("Organization ID"), "Demo");
  await userEvent.type(screen.getByLabelText("Email or mobile number"), "asha@demo.example");
  await userEvent.type(screen.getByLabelText("Password"), " spaced password ");
  await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
}

test("signs in and shows the account", async () => {
  answers["/auth/login"] = session("none");
  app();
  await enterPassword();
  await screen.findByRole("heading", { name: "Asha Menon" });
  expect(JSON.parse(calls.find((c) => c.path === "/auth/login")!.body)).toEqual({
    tenant: "demo",
    identifier: "asha@demo.example",
    password: " spaced password ",
    client_type: "web",
  });
});

test("keeps nothing secret in the browser's storage", async () => {
  answers["/auth/login"] = session("none");
  app();
  await enterPassword();
  await screen.findByRole("heading", { name: "Asha Menon" });
  expect(Object.keys(localStorage)).toEqual(["gatepass-organization"]);
  expect(sessionStorage).toHaveLength(0);
});

test("explains a refused password and moves the focus to it", async () => {
  answers["/auth/login"] = failure(401, "INVALID_CREDENTIALS", "These details do not match.");
  app();
  await enterPassword();
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toBe("These details do not match.");
  await waitFor(() => expect(document.activeElement).toBe(alert));
});

test("asks for a code when the account has two-step verification", async () => {
  answers["/auth/login"] = session("mfa_verify");
  answers["/auth/mfa/verify"] = [
    failure(422, "INVALID_CODE", "That code is not right."),
    session("none"),
  ];
  app();
  await enterPassword();
  await userEvent.type(await screen.findByLabelText("Code"), "123 456");
  await userEvent.click(screen.getByRole("button", { name: "Continue" }));
  await screen.findByText("That code is not right.");
  await userEvent.click(screen.getByRole("button", { name: "Continue" }));
  await screen.findByRole("heading", { name: "Asha Menon" });
  expect(calls.find((c) => c.path === "/auth/mfa/verify")!.body).toBe('{"code":"123456"}');
});

test("sets up two-step verification", async () => {
  answers["/auth/login"] = session("mfa_enroll");
  answers["/auth/mfa/enroll"] = { body: { secret: "ABCDEFGH", otpauth_url: "otpauth://totp/x" } };
  answers["/auth/mfa/verify"] = session("none");
  app();
  await enterPassword();
  await userEvent.click(await screen.findByRole("button", { name: "Show the QR code" }));
  await screen.findByRole("img", { name: /QR code/ });
  screen.getByText("ABCD EFGH");
  await userEvent.type(screen.getByLabelText("Code"), "123456");
  await userEvent.click(screen.getByRole("button", { name: "Continue" }));
  await screen.findByRole("heading", { name: "Asha Menon" });
});

test("a reset link sets the password and leaves the address bar", async () => {
  history.replaceState(null, "", "/set-password#token=abc.def");
  answers["/auth/password/set"] = { status: 204 };
  render(<SetPassword app="Administration" />);
  expect(location.hash).toBe("");
  await userEvent.type(screen.getByLabelText("New password"), "four unrelated words");
  await userEvent.type(screen.getByLabelText("Repeat it"), "something else");
  await userEvent.click(screen.getByRole("button", { name: "Save password" }));
  await screen.findByText(/two passwords are different/);
  await userEvent.clear(screen.getByLabelText("Repeat it"));
  await userEvent.type(screen.getByLabelText("Repeat it"), "four unrelated words");
  await userEvent.click(screen.getByRole("button", { name: "Save password" }));
  await screen.findByRole("heading", { name: "Password saved" });
  expect(JSON.parse(calls[0]!.body)).toEqual({
    token: "abc.def",
    password: "four unrelated words",
  });
});

/** jsdom cannot leave a page. */
function watchLocation() {
  const go = { assign: vi.fn(), replace: vi.fn() };
  const real = globalThis.location;
  vi.stubGlobal(
    "location",
    new Proxy({} as Location, {
      get: (_, key) => (key in go ? go[key as "assign"] : Reflect.get(real, key, real)),
    }),
  );
  return go;
}

test("goes to the provider to sign in with a company account", async () => {
  const { assign } = watchLocation();
  answers["/auth/company/start"] = [
    failure(404, "NO_COMPANY_SIGN_IN", "Use your password."),
    { body: { url: "https://login.example/authorize?state=s" } },
  ];
  app();
  const button = await screen.findByRole("button", { name: "Use your company account" });
  await userEvent.click(button); // Without the organization there is nowhere to go.
  expect(calls.some((c) => c.path === "/auth/company/start")).toBe(false);
  await userEvent.type(screen.getByLabelText("Organization ID"), "Demo");
  await userEvent.click(button);
  await screen.findByText("Use your password.");
  await userEvent.click(button);
  await waitFor(() =>
    expect(assign).toHaveBeenCalledWith("https://login.example/authorize?state=s"),
  );
  expect(calls.at(-1)!.body).toBe('{"tenant":"demo","app":"reception"}');
});

test("comes back from the provider signed in, with nothing left in the address", async () => {
  const { replace } = watchLocation();
  history.replaceState(null, "", "/company-sign-in?code=c1&state=s1");
  answers["/auth/company/finish"] = session("mfa_verify");
  answers["/auth/mfa/verify"] = session("none");
  render(<CompanySignIn app="Reception" />);
  expect(location.search).toBe("");
  await userEvent.type(await screen.findByLabelText("Code"), "123456");
  expect(replace).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole("button", { name: "Continue" }));
  await waitFor(() => expect(replace).toHaveBeenCalledWith("/"));
  // An earlier session of somebody else is not looked for.
  expect(calls.map((c) => c.path)).toEqual(["/auth/company/finish", "/auth/mfa/verify"]);
  expect(calls[0]!.body).toBe('{"state":"s1","code":"c1"}');
});

test("says why a company account does not open GatePass", async () => {
  history.replaceState(null, "", "/company-sign-in?code=c1&state=s1");
  answers["/auth/company/finish"] = failure(403, "NO_ACCOUNT", "Ask your administrator.");
  render(<CompanySignIn app="Administration" />);
  await screen.findByText("Ask your administrator.");
  screen.getByRole("link", { name: "Back to sign in" });
  cleanup();
  history.replaceState(null, "", "/company-sign-in?error=access_denied&state=s1");
  render(<CompanySignIn app="Administration" />);
  await screen.findByText(/was not completed/);
  expect(calls).toHaveLength(1);
});
