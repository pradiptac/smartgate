import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as LocalAuthentication from "expo-local-authentication";
import { router } from "expo-router";
import { renderRouter } from "expo-router/testing-library";
import { AppState } from "react-native";

import { Session, type Schemas } from "@gatepass/api-client";
import { secureDeviceStore, secureTokenStore } from "@gatepass/mobile-ui";

const mockStored = new Map<string, string>();
jest.mock("expo-secure-store", () => ({
  WHEN_UNLOCKED_THIS_DEVICE_ONLY: 6,
  getItem: jest.fn((key: string) => mockStored.get(key) ?? null),
  getItemAsync: jest.fn(async (key: string) => mockStored.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStored.set(key, value)),
  setItem: jest.fn((key: string, value: string) => void mockStored.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStored.delete(key)),
}));
let mockLanguages = ["en"];
jest.mock("expo-localization", () => ({
  getLocales: () => mockLanguages.map((languageCode) => ({ languageCode })),
}));
jest.mock("expo-crypto", () => ({ randomUUID: jest.requireActual("node:crypto").randomUUID }));
let mockConnected = true;
jest.mock("expo-network", () => ({ useNetworkState: () => ({ isConnected: mockConnected }) }));
let mockLevel = 1;
let mockHolder = true;
jest.mock("expo-local-authentication", () => ({
  SecurityLevel: { NONE: 0 },
  getEnrolledLevelAsync: jest.fn(async () => mockLevel),
  authenticateAsync: jest.fn(async () => ({ success: mockHolder })),
}));
type CameraProps = { enableTorch: boolean; onBarcodeScanned?: (code: { data: string }) => void };
let mockCamera: CameraProps | undefined;
let mockPermission = { granted: true, canAskAgain: true };
const mockAsk = jest.fn();
jest.mock("expo-camera", () => ({
  CameraView: (props: CameraProps) => {
    mockCamera = props;
    return null;
  },
  useCameraPermissions: () => [mockPermission, mockAsk],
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
const code = "https://visit.example/p#secret-token";
const gate: Schemas["Station"] = {
  id,
  name: "Main gate",
  gate_type: "both",
  location_id: id,
  location_name: "Main office",
  timezone: "Asia/Kolkata",
  allowed: true,
};
const preview: Schemas["ScanPreview"] = {
  decision: "requires_operator_confirmation",
  reason_code: "PASS_VALID",
  message: null,
  location_name: "Main office",
  timezone: "Asia/Kolkata",
  visitor: {
    pass_number: "VP-1",
    full_name: "Meera Nair",
    organization: "Blue Tools",
    category: null,
    photo_url: null,
    meeting_person: "Asha Menon",
    department: null,
    purpose: "Pump maintenance",
    identity_status: "verified",
    scheduled_start: "2027-01-04T04:30:00Z",
    scheduled_end: "2027-01-04T05:30:00Z",
    valid_from: "2027-01-04T04:00:00Z",
    valid_until: "2027-01-04T06:30:00Z",
    checked_in_at: null,
    watch: false,
  },
};

type Call = { path: string; body: Record<string, unknown> | undefined; key: string | null };
let calls: Call[] = [];
let answers: Record<string, () => Response | Promise<Response>> = {};
const sent = (path: string) => calls.filter((call) => call.path === path);
const permissions = ["gate.scan", "gate.event.read", "emergency.read", "device.register"];

const tokens = () =>
  Response.json({
    access_token: "access",
    token_type: "Bearer",
    expires_at: new Date(Date.now() + 600_000).toISOString(),
    next: "none",
    refresh_token: "refresh",
  });
const stations = (device_status: string | null, items: Schemas["Station"][]) => () =>
  Response.json({ device_status, items });
const usual: typeof answers = {
  "/auth/login": tokens,
  "/auth/refresh": tokens,
  "/auth/me": () =>
    Response.json({
      id,
      display_name: "Imran Shaikh",
      employee_id: null,
      tenant: { id, name: "Demo Works", slug: "demo" },
      roles: [],
      permissions,
      device: null,
    }),
  "/gate/gates": stations("active", [gate]),
  "/gate/emergency-register": () =>
    Response.json({ generated_at: "2027-01-04T04:31:00Z", locations: [] }),
  "/gate/scan/validate": () => Response.json(preview),
  "/gate/entry/authorize": () =>
    Response.json({
      visit_id: id,
      full_name: "Meera Nair",
      direction: "entry",
      at: "2027-01-04T04:31:00Z",
    }),
};

let changeState: (state: string) => void;
beforeEach(() => {
  jest.useRealTimers(); // Each opening of the app replaces them.
  jest.clearAllMocks();
  calls = [];
  answers = {};
  mockConnected = mockHolder = true;
  mockLevel = 1;
  mockLanguages = ["en"];
  mockCamera = undefined;
  mockPermission = { granted: true, canAskAgain: true };
  mockStored.clear();
  const listeners = new Set<(state: string) => void>();
  changeState = (state) => listeners.forEach((listener) => listener(state));
  jest.spyOn(AppState, "addEventListener").mockImplementation((_, listener) => {
    const tell = listener as (state: string) => void;
    listeners.add(tell);
    return { remove: () => listeners.delete(tell) } as ReturnType<typeof AppState.addEventListener>;
  });
  mockSession = new Session({
    baseUrl: "http://localhost:8080/api/v1",
    clientType: "security_mobile",
    store: secureTokenStore,
    deviceStore: secureDeviceStore,
  });
  globalThis.fetch = (async (input: Request | string, init?: RequestInit) => {
    const request = new Request(input, init);
    const path = new URL(request.url).pathname.replace("/api/v1", "");
    const text = await request.text();
    calls.push({
      path,
      body: text ? JSON.parse(text) : undefined,
      key: request.headers.get("Idempotency-Key"),
    });
    const answer = answers[path] ?? usual[path];
    if (answer) return answer();
    return Response.json({ items: [], next_cursor: null });
  }) as typeof fetch;
});

const button = (name: string) => screen.getByRole("button", { name });
const press = async (name: string) => fireEvent.press(await screen.findByRole("button", { name }));
async function signIn() {
  await renderRouter("./src/app", { initialUrl: "/" });
  await fireEvent.changeText(await screen.findByLabelText("Organization ID"), "demo");
  await fireEvent.changeText(screen.getByLabelText("Password"), "secret");
  await fireEvent.press(button("Sign in"));
}
/** The camera sees something. */
const see = (data: string) => act(async () => mockCamera?.onBarcodeScanned?.({ data }));
const pass = (ms: number) => act(async () => void jest.advanceTimersByTime(ms));
async function scan() {
  await signIn();
  await waitFor(() => expect(mockCamera).toBeDefined());
  await see(code);
  await screen.findByText("Pass is valid");
}

test("registers the phone, keeps its credential and shows it at the next sign-in", async () => {
  answers["/gate/gates"] = stations(null, [{ ...gate, allowed: false }]);
  answers["/gate/devices/register"] = () =>
    Response.json({ id, status: "pending", device_token: "device" }, { status: 201 });
  await signIn();
  await press("Ask for approval");
  await screen.findByText("Give this phone a name.");
  await fireEvent.changeText(screen.getByLabelText("Name of this phone"), "Main gate 1");
  answers["/gate/gates"] = stations("pending", [{ ...gate, allowed: false }]);
  await press("Ask for approval");
  await screen.findByText("Waiting for approval");
  expect(sent("/gate/devices/register")[0]!.body).toEqual({
    name: "Main gate 1",
    platform: "ios",
    location_id: id,
  });
  // It outlives the person. The next one works with the same phone.
  await act(() => mockSession.signOut());
  expect([...mockStored.values()]).toEqual(["device"]);
  await fireEvent.changeText(await screen.findByLabelText("Password"), "other");
  await press("Sign in");
  await waitFor(() => expect(sent("/auth/login")).toHaveLength(2));
  expect(sent("/auth/login").map((call) => call.body!.device_token)).toEqual([undefined, "device"]);
});

test("a scan lets nobody in, and one confirmation counts once", async () => {
  await signIn();
  await waitFor(() => expect(mockCamera).toBeDefined());
  const camera = mockCamera!;
  await act(async () => {
    camera.onBarcodeScanned!({ data: code });
    camera.onBarcodeScanned!({ data: code });
  });
  await screen.findByText("Pass is valid");
  expect(sent("/gate/scan/validate")).toHaveLength(1);
  expect(sent("/gate/entry/authorize")).toHaveLength(0);
  expect(screen).toHavePathname("/decision");

  answers["/gate/entry/authorize"] = () => {
    throw new TypeError("Network request failed");
  };
  await press("Let in");
  await screen.findByText(/can't be reached/);
  delete answers["/gate/entry/authorize"];
  await press("Let in");
  await screen.findByText("Meera Nair is in");
  expect(screen.getByText("Recorded at 10:01 AM.")).toBeOnTheScreen();
  const [first, second, ...more] = sent("/gate/entry/authorize");
  expect(more).toEqual([]);
  expect(first!.key).toMatch(/^[0-9a-f-]{36}$/);
  expect(second).toEqual(first);
  // Nothing about the pass was written to the phone.
  expect([...mockStored.values()].join()).not.toContain("secret-token");
});

test("a refused pass offers no way in", async () => {
  answers["/gate/scan/validate"] = () =>
    Response.json({
      ...preview,
      decision: "denied",
      reason_code: "VISITOR_RESTRICTED",
      message: "This person is not allowed in. Call your supervisor.",
    });
  await signIn();
  await waitFor(() => expect(mockCamera).toBeDefined());
  await see(code);
  await screen.findByText("Not allowed in");
  expect(screen.queryByRole("button", { name: "Let in" })).toBeNull();
  await press("Scan the next");
  await waitFor(() => expect(screen).toHavePathname("/"));
  // Back at the scanner that was there before, not at a second one on top of it.
  expect(router.canGoBack()).toBe(false);
});

test("a scan is forgotten after two minutes, and when the app is left", async () => {
  await scan();
  await pass(121_000);
  await waitFor(() => expect(screen).toHavePathname("/"));
  await see(code);
  await screen.findByText("Pass is valid");
  await act(async () => changeState("background"));
  await waitFor(() => expect(screen).toHavePathname("/"));
});

test("without a connection it checks nobody and says so", async () => {
  mockConnected = false;
  await signIn();
  await screen.findByText(/This phone has no connection/);
  expect(mockCamera?.onBarcodeScanned).toBeUndefined();
});

test("asks for the camera, and leads to the settings once the phone no longer asks", async () => {
  mockPermission = { granted: false, canAskAgain: true };
  await signIn();
  await press("Allow the camera");
  expect(mockAsk).toHaveBeenCalledTimes(1);
  mockPermission = { granted: false, canAskAgain: false };
  await fireEvent.press(screen.getByRole("radio", { name: "Going out" }));
  await screen.findByRole("button", { name: "Open settings" });
});

test("turns the flashlight on", async () => {
  await signIn();
  await fireEvent.press(await screen.findByRole("switch", { name: "Flashlight" }));
  expect(mockCamera!.enableTorch).toBe(true);
});

test("the way without a scan is only there for those who may use it", async () => {
  await signIn();
  await waitFor(() => expect(mockCamera).toBeDefined());
  expect(screen.queryByRole("button", { name: "No code to scan" })).toBeNull();
});

test("a session from earlier opens only for whoever can unlock the phone", async () => {
  mockStored.set("gatepass.refresh-token", "refresh");
  mockHolder = false;
  await renderRouter("./src/app", { initialUrl: "/" });
  await screen.findByText("Locked");
  await waitFor(() => expect(LocalAuthentication.authenticateAsync).toHaveBeenCalledTimes(1));
  expect(screen.getByText("Locked")).toBeOnTheScreen();
  expect(sent("/gate/gates")).toHaveLength(0);
  mockHolder = true;
  await press("Unlock");
  await screen.findByRole("radio", { name: "Coming in" });
});

test("a phone without a screen lock needs the password again", async () => {
  mockStored.set("gatepass.refresh-token", "refresh");
  mockLevel = 0;
  await renderRouter("./src/app", { initialUrl: "/" });
  await screen.findByText(/This phone has no screen lock/);
  expect(screen.queryByRole("button", { name: "Unlock" })).toBeNull();
  await press("Sign in again");
  await screen.findByLabelText("Password");
});

test("locks when the app was away or nobody touched it", async () => {
  mockHolder = false;
  await scan();
  await act(async () => changeState("background"));
  await pass(30_000);
  await act(async () => changeState("active"));
  expect(screen.queryByText("Locked")).toBeNull();
  await pass(11 * 60_000);
  await screen.findByText("Locked");
  await waitFor(() => expect(LocalAuthentication.authenticateAsync).toHaveBeenCalledTimes(1));
  mockHolder = true;
  await press("Unlock");
  await screen.findByRole("radio", { name: "Coming in" });
  mockHolder = false;
  await act(async () => changeState("background"));
  jest.setSystemTime(Date.now() + 61_000);
  await act(async () => changeState("active"));
  await screen.findByText("Locked");
});

test("a revoked phone is signed out", async () => {
  await signIn();
  await screen.findByRole("radio", { name: "Coming in" });
  const gone = () =>
    Response.json(
      { error: { code: "UNAUTHENTICATED", message: "Sign in.", fields: {}, request_id: "r" } },
      { status: 401 },
    );
  answers["/gate/gates"] = answers["/auth/refresh"] = gone;
  await pass(6_000);
  await screen.findByLabelText("Password");
  expect(mockStored.has("gatepass.refresh-token")).toBe(false);
});

test("an alert goes to one location, and once however often it is pressed", async () => {
  const warehouse = "5e0b7a11-3c1d-4b52-8f0e-2a90c1d3e4f5";
  permissions.push("emergency.alert");
  const place = (key: string, name: string) => ({
    id: key,
    name,
    timezone: "Asia/Kolkata",
    people: [],
  });
  answers["/gate/emergency-register"] = () =>
    Response.json({
      generated_at: "2027-01-04T04:31:00Z",
      locations: [place(id, "Main office"), place(warehouse, "Warehouse")],
    });
  answers["/gate/emergency-alerts"] = () =>
    Response.json(
      { error: { code: "X", message: "Try again.", request_id: "r" } },
      { status: 503 },
    );
  await signIn();
  await screen.findByRole("radio", { name: "Coming in" });
  await act(async () => router.push("/send-alert"));
  await screen.findByText("Choose the location first.");
  await fireEvent.press(await screen.findByRole("radio", { name: "Warehouse" }));
  await fireEvent.press(screen.getByRole("radio", { name: "All clear" }));
  expect(screen.getByLabelText("What to do")).toHaveDisplayValue(/emergency is over/);
  await press("Send alert");
  await screen.findByText("Try again.");
  await press("Send alert");
  const posts = () => sent("/gate/emergency-alerts").filter(({ body }) => body);
  await waitFor(() => expect(posts()).toHaveLength(2));
  expect(posts()[0]!.body).toMatchObject({ location_id: warehouse, kind: "all_clear" });
  expect(posts()[1]!.key).toBe(posts()[0]!.key);
  permissions.pop();
});

test("a guard chooses Hindi before signing in, and the phone remembers it", async () => {
  await renderRouter("./src/app", { initialUrl: "/" });
  await fireEvent.changeText(await screen.findByLabelText("Organization ID"), "demo");
  await fireEvent.press(screen.getByRole("radio", { name: "हिन्दी" }));
  // What was typed before is still there.
  expect(screen.getByLabelText("संस्था की आईडी")).toHaveDisplayValue("demo");
  answers["/auth/login"] = () =>
    Response.json(
      {
        error: {
          code: "INVALID_CREDENTIALS",
          message: "The details do not match an account, or the account is temporarily locked.",
          fields: {},
          request_id: "r",
        },
      },
      { status: 401 },
    );
  await press("साइन इन करें");
  await screen.findByText(/यह जानकारी किसी खाते से मेल नहीं खाती/);
  delete answers["/auth/login"];
  await press("साइन इन करें");
  await waitFor(() => expect(mockCamera).toBeDefined());
  await see(code);
  await screen.findByText("पास सही है");
  expect(screen.getByRole("button", { name: "रोकें" })).toBeOnTheScreen();
  await press("अंदर आने दें");
  await screen.findByText("Meera Nair: प्रवेश दर्ज हुआ");
  expect(mockStored.get("gatepass.language")).toBe("hi");
});

test("a phone in Hindi speaks Hindi, also about a pass that is refused", async () => {
  // The phone's first language is one that GatePass does not speak.
  mockLanguages = ["ta", "hi", "en"];
  answers["/gate/scan/validate"] = () =>
    Response.json({
      ...preview,
      decision: "denied",
      reason_code: "PASS_TOO_EARLY",
      message: "This pass does not work yet.",
    });
  await renderRouter("./src/app", { initialUrl: "/" });
  await press("साइन इन करें");
  await waitFor(() => expect(mockCamera).toBeDefined());
  await see(code);
  await screen.findByText("अभी समय नहीं हुआ");
  const advice = screen.getByText(/^यह पास अभी चालू नहीं हुआ है। यह .* से चलेगा।$/);
  expect(advice).toHaveTextContent(/सोम, 4 जन/);
  expect(screen.queryByRole("button", { name: "अंदर आने दें" })).toBeNull();
});

test("the usual alert is in the language of the guard and in English", async () => {
  mockLanguages = ["hi"];
  permissions.push("emergency.alert");
  answers["/gate/emergency-register"] = () =>
    Response.json({
      generated_at: "2027-01-04T04:31:00Z",
      locations: [{ id, name: "Main office", timezone: "Asia/Kolkata", people: [] }],
    });
  await renderRouter("./src/app", { initialUrl: "/" });
  await press("साइन इन करें");
  await waitFor(() => expect(mockCamera).toBeDefined());
  await act(async () => router.push("/send-alert"));
  await screen.findByText("क्या करना है");
  await press("अलर्ट भेजें");
  const posts = () => sent("/gate/emergency-alerts").filter(({ body }) => body);
  await waitFor(() => expect(posts()).toHaveLength(1));
  const { message } = posts()[0]!.body as { message: string };
  expect(message).toMatch(/^सबसे पास के दरवाज़े से .* Leave the building now .*lifts\.$/);
  // The server takes no more than this.
  expect(message.length).toBeLessThanOrEqual(300);
  permissions.pop();
});
