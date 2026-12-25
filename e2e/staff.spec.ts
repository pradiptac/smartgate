import { expect, test } from "@playwright/test";

import { expectAccessible, joinAsAdministrator, reception, signIn, watchConsole } from "./support";

test("reception signs in, stays signed in after a reload, and signs out", async ({
  page,
  context,
}) => {
  const checkConsole = watchConsole(page);
  await page.goto(`${reception}/account`);
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await expectAccessible(page);

  await signIn(page, "demo", "reception@demo.example", "wrong password");
  await expect(page.getByRole("alert").first()).toBeFocused();
  await signIn(page, "demo", "reception@demo.example", "gatepass-demo-1");
  await expect(page.getByRole("heading", { name: "Ravi Iyer" })).toBeVisible();
  await expect(page.getByText("(this one)")).toBeVisible();
  await expectAccessible(page);

  const cookie = (await context.cookies()).find((c) => c.name === "gatepass_refresh");
  expect(cookie).toMatchObject({ httpOnly: true, sameSite: "Strict", path: "/api/v1/auth" });
  expect(await page.evaluate(() => document.cookie)).toBe("");

  await page.reload();
  await expect(page.getByRole("heading", { name: "Ravi Iyer" })).toBeVisible();
  await page.locator("header").getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  checkConsole();
});

test("an invited administrator sets a password and two-step verification", async ({
  page,
  request,
}) => {
  const checkConsole = watchConsole(page);
  await joinAsAdministrator(page, request);
  await expect(page.getByRole("heading", { name: "Today" })).toBeVisible();
  await expect(page.getByRole("link", { name: /there is no privacy notice/ })).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("link", { name: "Your account" }).click();
  await expect(page.getByRole("heading", { name: "Meera Rao" })).toBeVisible();
  await expectAccessible(page);
  checkConsole();
});
