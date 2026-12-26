import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as Notifications from "expo-notifications";
import { renderRouter } from "expo-router/testing-library";
import * as SecureStore from "expo-secure-store";

import { Session, type Schemas } from "@gatepass/api-client";
import { describeFailure, Failed, secureTokenStore, watchForFailures } from "@gatepass/mobile-ui";

import { visitInLink } from "./links";

const mockStored = new Map<string, string>();
jest.mock("expo-secure-store", () => ({
  WHEN_UNLOCKED_THIS_DEVICE_ONLY: 6,
  getItemAsync: jest.fn(async (key: string) => mockStored.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStored.set(key, value)),
  setItem: jest.fn((key: string, value: string) => void mockStored.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStored.delete(key)),
}));
let mockResponse: unknown = null;
let mockGranted = false;
jest.mock("expo-crypto", () => ({ randomUUID: jest.requireActual("node:crypto").randomUUID }));
jest.mock("expo-device", () => ({ isDevice: true }));
jest.mock("expo-constants", () => {
  const actual = jest.requireActual("expo-constants");
  return {
    ...actual,
    __esModule: true,
    default: { ...actual.default, expoConfig: { extra: { eas: { projectId: "project" } } } },
  };
});
jest.mock("expo-notifications", () => ({
  AndroidImportance: { HIGH: 4 },
  setNotificationHandler: jest.fn(),
  useLastNotificationResponse: () => mockResponse,
  clearLastNotificationResponse: jest.fn(),
  addNotificationReceivedListener: () => ({ remove: jest.fn() }),
  addPushTokenListener: () => ({ remove: jest.fn() }),
  setNotificationChannelAsync: jest.fn(async () => null),
  getPermissionsAsync: jest.fn(async () => ({ granted: mockGranted, canAskAgain: true })),
  requestPermissionsAsync: jest.fn(async () => ({ granted: (mockGranted = true) })),
  getExpoPushTokenAsync: jest.fn(async () => ({ data: "ExponentPushToken[abcdefgh]" })),
}));

let mockSession: Session;
jest.mock("./session", () => ({
  // The app reads its session once, so this stands for the one of the test that runs.
  session: new Proxy(
    {},
    {
      get(_, key) {
        const value = Reflect.get(mockSession, key, mockSession);
        return typeof value === "function" ? value.bind(mockSession) : value;
      },
    },
  ),
}));

const id = "0b0e1a52-6f0f-4f0c-9a44-5f1b0a6f7c11";
const requestId = "8a0e1a52-6f0f-4f0c-9a44-5f1b0a6f7c12";
const visit: Schemas["BookingDetail"] = {
  id,
  status: "pending_approval",
  source: "online",
  purpose: "Quotation",
  category: null,
  scheduled_start: "2027-01-04T04:30:00Z",
  scheduled_end: "2027-01-04T05:30:00Z",
  location: { id, name: "Main office", timezone: "Asia/Kolkata" },
  meeting_person: { id, full_name: "Asha Menon", department: null },
  organization: "Bose Engineering",
  people: [
    {
      visitor_id: id,
      full_name: "Tara Bose",
      is_primary: true,
      identity_status: "pending",
      checked_in_at: null,
      checked_out_at: null,
    },
  ],
  request: { id: requestId, expires_at: "2027-01-02T04:30:00Z", moved: null },
  needs_fallback: false,
  decision: null,
  created_at: "2027-01-01T04:30:00Z",
  history: [],
};

type Call = { method: string; path: string; body: unknown; key: string | null };
let calls: Call[] = [];
/** Answers for a method and path, in place of the usual ones. */
let answers: Record<string, () => Response | Promise<Response>> = {};
const sent = (method: string, path: string) =>
  calls.filter((call) => call.method === method && call.path === path);

const usual: Record<string, () => Response> = {
  "POST /auth/login": () => tokens(),
  "POST /auth/refresh": () => tokens(),
  "GET /auth/me": () =>
    Response.json({
      id,
      display_name: "Asha Menon",
      employee_id: id,
      tenant: { id, name: "Demo Works", slug: "demo" },
      roles: [{ key: "employee", name: "Employee", tenant_wide: true, scopes: [] }],
      permissions: [
        "booking.read.own",
        "booking.approve.own",
        "booking.reject.own",
        "booking.create",
      ],
      device: null,
    }),
  "GET /employee/bookings/pending": () => Response.json({ items: [visit], next_cursor: null }),
  "GET /employee/visitors/inside": () => Response.json({ items: [] }),
  [`GET /employee/bookings/${id}`]: () => Response.json(visit),
  "GET /employee/notifications": () => Response.json({ items: [], next_cursor: null, unread: 0 }),
  "GET /public/demo/locations": () =>
    Response.json({
      items: [{ id, name: "Main office", timezone: "Asia/Kolkata", address: {} }],
      next_cursor: null,
    }),
  "GET /reception/visit-categories": () => Response.json({ items: [] }),
};

const tokens = () =>
  Response.json({
    access_token: "access",
    token_type: "Bearer",
    expires_at: new Date(Date.now() + 600_000).toISOString(),
    next: "none",
    refresh_token: "refresh",
  });

const refusal = (status: number, code: string, message: string) =>
  Response.json({ error: { code, message, fields: {}, request_id: "req_1" } }, { status });

// The tabs load ahead what the test renderer does not have.
const complain = console.error;
jest.spyOn(console, "error").mockImplementation((...args) => {
  if (!String(args[0]).includes("'PRELOAD'")) complain(...args);
});

beforeEach(() => {
  jest.useRealTimers(); // Each opening of the app replaces them.
  calls = [];
  answers = {};
  mockResponse = null;
  mockGranted = false;
  mockStored.clear();
  start();
  globalThis.fetch = (async (input: Request | string, init?: RequestInit) => {
    const request = new Request(input, init);
    const path = new URL(request.url).pathname.replace("/api/v1", "");
    const text = await request.text();
    calls.push({
      method: request.method,
      path,
      body: text ? JSON.parse(text) : undefined,
      key: request.headers.get("Idempotency-Key"),
    });
    const name = `${request.method} ${path}`;
    const answer = answers[name] ?? usual[name];
    if (answer) return answer();
    if (request.method === "GET") return Response.json({ items: [], next_cursor: null });
    return new Response(null, { status: 204 });
  }) as typeof fetch;
});
/** The app as it starts, with nothing in memory. */
function start() {
  mockSession = new Session({
    baseUrl: "http://localhost:8080/api/v1",
    clientType: "employee_mobile",
    store: secureTokenStore,
  });
}

const button = (name: string) => screen.getByRole("button", { name });
/** Opens the app of somebody who signed in earlier. */
async function open(initialUrl = "/") {
  mockStored.set("gatepass.refresh-token", "refresh");
  return renderRouter("./src/app", { initialUrl });
}

test("signs in, keeps the token in secure storage and removes it at sign-out", async () => {
  await renderRouter("./src/app", { initialUrl: "/profile" });
  await fireEvent.changeText(await screen.findByLabelText("Organization ID"), " Demo ");
  await fireEvent.changeText(screen.getByLabelText("Email or mobile number"), "a@demo.example");
  await fireEvent.changeText(screen.getByLabelText("Password"), "secret");
  await fireEvent.press(button("Sign in"));
  await screen.findByText("Needs your answer");
  expect(sent("POST", "/auth/login")[0]!.body).toEqual({
    tenant: "demo",
    identifier: "a@demo.example",
    password: "secret",
    client_type: "employee_mobile",
  });
  expect([...mockStored.values()]).toEqual(["refresh"]);
  expect(SecureStore.setItemAsync).toHaveBeenCalledWith(expect.any(String), "refresh", {
    keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY,
  });
});

test("sends an approval for the request that shows, once", async () => {
  await open(`/visits/${id}`);
  await fireEvent.press(await screen.findByRole("button", { name: "Approve" }));
  await fireEvent.changeText(
    await screen.findByLabelText("Message to the visitor (optional)"),
    " Ask for me ",
  );
  let finish = () => {};
  answers[`POST /employee/bookings/${id}/approve`] = () =>
    new Promise((resolve) => (finish = () => resolve(new Response(null, { status: 204 }))));
  await fireEvent.press(button("Approve visit"));
  await fireEvent.press(button("Approve visit"));
  finish();
  await waitFor(() => expect(screen).toHavePathname(`/visits/${id}`));
  expect(sent("POST", `/employee/bookings/${id}/approve`).map((call) => call.body)).toEqual([
    { request_id: requestId, comment: "Ask for me" },
  ]);
});

test("asks for a reason before it declines, and shows why the server refuses", async () => {
  const path = `/employee/bookings/${id}/reject`;
  const message = "This visit has changed. Look at it again.";
  answers[`POST ${path}`] = () => refusal(409, "REQUEST_CHANGED", message);
  await open(`/visits/${id}/decline`);
  await fireEvent.press(await screen.findByRole("button", { name: "Decline visit" }));
  await screen.findByText("Give a reason. The visitor sees it.");
  expect(sent("POST", path)).toHaveLength(0);
  await fireEvent.changeText(screen.getByLabelText("Reason"), "On leave");
  await fireEvent.press(button("Decline visit"));
  await screen.findByText(message);
  expect(screen).toHavePathname(`/visits/${id}/decline`);
});

test("keeps the key of an invitation whose answer got lost", async () => {
  answers["POST /employee/invitations"] = () => {
    throw new TypeError("Network request failed");
  };
  await open("/invite");
  const send = async () => fireEvent.press(button("Send invitation"));
  await screen.findByLabelText("Visitor’s full name");
  await waitFor(() => expect(sent("GET", "/public/demo/locations")).toHaveLength(1));
  await send();
  await screen.findByText("Enter the visitor's name.");
  await screen.findByText("Choose a day and when the visit starts.");
  await fireEvent.changeText(screen.getByLabelText("Visitor’s full name"), "Kabir Sen");
  await fireEvent.changeText(screen.getByLabelText("Mobile number"), "98765 43210");
  await fireEvent.changeText(screen.getByLabelText("Purpose"), "Lift");
  for (const label of ["Day", "From", "Until"]) await fireEvent.press(button(label));
  await send();
  await screen.findByText(/can't be reached/);
  answers["POST /employee/invitations"] = () => Response.json({ id }, { status: 201 });
  await send();
  await waitFor(() => expect(screen).toHavePathname(`/visits/${id}`));
  const [first, second] = sent("POST", "/employee/invitations");
  expect(first!.key).toMatch(/^[0-9a-f-]{36}$/);
  expect(second).toEqual(first);
  expect(first!.body).toMatchObject({ location_id: id, visitor: { full_name: "Kabir Sen" } });
});

test("opens what an alert is about, and only by its ID", async () => {
  const alert = (data: object) => ({ notification: { request: { content: { data } } } });
  mockResponse = alert({ type: "arrived", booking_id: id });
  await open();
  await waitFor(() => expect(screen).toHavePathname(`/visits/${id}`));
  await screen.unmount();
  start();
  mockResponse = alert({ type: "arrived", booking_id: "../../sign-in" });
  await open();
  await waitFor(() => expect(screen).toHavePathname("/notifications"));
});

test("follows a link after the sign-in", async () => {
  const link = jest.spyOn(jest.requireMock("expo-linking"), "useLinkingURL");
  link.mockReturnValue(`gatepass-employee://visits/${id}`);
  await renderRouter("./src/app", { initialUrl: "/" });
  await fireEvent.changeText(await screen.findByLabelText("Password"), "secret");
  await fireEvent.press(button("Sign in"));
  await waitFor(() => expect(screen).toHavePathname(`/visits/${id}`));
  link.mockRestore();
});

test.each([
  [`gatepass-employee://visits/${id}`, id],
  [`exp+gatepass-employee://x/visits/${id}?a=b`, id],
  ["gatepass-employee://visits/1", undefined],
  ["gatepass-employee://invite", undefined],
  [null, undefined],
])("reads the visit in %s", (url, expected) => expect(visitInLink(url)).toBe(expected));

test("registers the phone only after its owner agrees, and says so to the server", async () => {
  await open("/profile");
  // The first screen, which is behind this one, offers it as well.
  await waitFor(() =>
    expect(screen.getAllByRole("button", { name: "Turn on alerts" })).toHaveLength(2),
  );
  await fireEvent.press(screen.getAllByRole("button", { name: "Turn on alerts" })[1]!);
  await screen.findByRole("button", { name: "Turn off alerts" });
  expect(Notifications.requestPermissionsAsync).toHaveBeenCalledTimes(1);
  expect(sent("PUT", "/auth/push-token").map((call) => call.body)).toEqual([
    { token: "ExponentPushToken[abcdefgh]", platform: "ios" },
  ]);
  await fireEvent.press(button("Turn off alerts"));
  await waitFor(() => expect(sent("DELETE", "/auth/push-token")).toHaveLength(1));
});

test("an outdated app asks for the update and keeps the session", async () => {
  answers["POST /auth/refresh"] = () =>
    Response.json({ error: { code: "APP_OUTDATED", message: "Too old." } }, { status: 426 });
  await open();
  expect(await screen.findByText("Update the app")).toBeOnTheScreen();
  expect(mockStored.get("gatepass.refresh-token")).toBe("refresh");
  delete answers["POST /auth/refresh"];
  await fireEvent.press(button("Try again"));
  await screen.findByText("Needs your answer");
  expect(mockSession.status).toBe("signed_in");
});

describe("reports of failures", () => {
  test("come from a screen that could not be shown, which offers to try again", async () => {
    watchForFailures({
      baseUrl: "http://localhost:8080/api/v1",
      clientType: "employee_mobile",
      version: "1.4.0",
    });
    const retry = jest.fn();
    await render(<Failed app="GatePass" error={new TypeError("Meera Nair")} retry={retry} />);
    expect(screen.getByText("This screen has a fault")).toBeOnTheScreen();
    expect(screen.queryByText(/Meera/)).toBeNull();
    await waitFor(() => expect(sent("POST", "/app-failures")).toHaveLength(1));
    expect(sent("POST", "/app-failures")[0]!.body).toMatchObject({
      error: "TypeError",
      fatal: false,
    });
    await fireEvent.press(button("Try again"));
    expect(retry).toHaveBeenCalled();
  });

  const release = `TypeError: Meera Nair, 98400 12345 (seen at 4:5)
    at openVisit (address at index.android.bundle:1:18922)
    at anonymous (address at index.android.bundle:1:7)
    at http://localhost:8080/visits/private-id:3:4`;

  test("say where the code failed, and nothing about anybody", () => {
    const error = new TypeError("Meera Nair, 98400 12345 (seen at 4:5)");
    error.stack = release;
    const report = describeFailure(error, true);
    expect(report).toEqual({
      error: "TypeError",
      fatal: true,
      frames: ["openVisit@1:18922", "anonymous@1:7", expect.stringMatching(/^\w*@3:4$/)],
    });
    expect(JSON.stringify(report)).not.toMatch(/Meera|98400|private/);
    expect(describeFailure("Meera Nair", false)).toEqual({
      error: "Unknown",
      fatal: false,
      frames: [],
    });
  });

  test("are kept when the app closes, and sent once at the next start", async () => {
    const before = jest.fn();
    ErrorUtils.setGlobalHandler(before);
    const app = { baseUrl: "http://localhost:8080/api/v1", clientType: "employee_mobile" as const };
    watchForFailures({ ...app, version: "1.4.0" });
    ErrorUtils.getGlobalHandler()(new RangeError("Meera Nair"), true);
    expect(before).toHaveBeenCalledWith(expect.any(RangeError), true);
    expect(mockStored.get("gatepass.failure")).toMatch(/RangeError/);
    expect(sent("POST", "/app-failures")).toHaveLength(0);

    watchForFailures({ ...app, version: "1.4.0" });
    await waitFor(() => expect(sent("POST", "/app-failures")).toHaveLength(1));
    expect(sent("POST", "/app-failures")[0]!.body).toMatchObject({
      app: "employee_mobile",
      version: "1.4.0",
      error: "RangeError",
      fatal: true,
    });
    expect(mockStored.has("gatepass.failure")).toBe(false);
  });
});
