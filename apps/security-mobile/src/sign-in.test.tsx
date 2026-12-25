import { fireEvent, render, screen } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";

import { SessionProvider, useSession } from "@gatepass/api-client/react";
import { AccountDetails, SignedIn, SignInScreen } from "@gatepass/mobile-ui";

import { session } from "./session";

const mockStored = new Map<string, string>();
jest.mock("expo-secure-store", () => ({
  WHEN_UNLOCKED_THIS_DEVICE_ONLY: 6,
  getItemAsync: jest.fn(async (key: string) => mockStored.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStored.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStored.delete(key)),
}));

const requests: { path: string; body: string }[] = [];
beforeEach(() => {
  globalThis.fetch = (async (request: Request) => {
    const path = new URL(request.url).pathname.replace("/api/v1", "");
    requests.push({ path, body: await request.text() });
    if (path === "/auth/logout") return new Response(null, { status: 204 });
    if (path === "/auth/me") {
      return Response.json({
        display_name: "Imran Shaikh",
        tenant: { name: "Demo Works" },
        roles: [],
      });
    }
    return Response.json({
      access_token: "access",
      token_type: "Bearer",
      expires_at: new Date(Date.now() + 600_000).toISOString(),
      next: "none",
      refresh_token: "refresh",
    });
  }) as typeof fetch;
});

function App() {
  const { status } = useSession();
  if (status !== "signed_in") return <SignInScreen app="GatePass Security" />;
  return (
    <SignedIn>
      <AccountDetails />
    </SignedIn>
  );
}

test("signs in, keeps the token in secure storage and removes it at sign-out", async () => {
  await render(
    <SessionProvider session={session}>
      <App />
    </SessionProvider>,
  );
  await fireEvent.changeText(await screen.findByLabelText("Organization ID"), " Demo ");
  await fireEvent.changeText(screen.getByLabelText("Email or mobile number"), "a@demo.example");
  await fireEvent.changeText(screen.getByLabelText("Password"), "secret");
  await fireEvent.press(screen.getByRole("button", { name: "Sign in" }));

  await screen.findByText("Imran Shaikh");
  expect(JSON.parse(requests[0]!.body)).toEqual({
    tenant: "demo",
    identifier: "a@demo.example",
    password: "secret",
    client_type: "security_mobile",
  });
  expect([...mockStored.values()]).toEqual(["refresh"]);
  expect(SecureStore.setItemAsync).toHaveBeenCalledWith(expect.any(String), "refresh", {
    keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY,
  });

  await fireEvent.press(screen.getByRole("button", { name: "Sign out" }));
  await screen.findByLabelText("Organization ID");
  expect(mockStored.size).toBe(0);
});
