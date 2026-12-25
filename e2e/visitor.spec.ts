import { expect, test } from "@playwright/test";

import { expectAccessible, newestMessage, visitor, watchConsole } from "./support";

test("a visitor verifies a mobile number with the keyboard alone", async ({ page, request }) => {
  const checkConsole = watchConsole(page);
  const started = new Date();
  const number = `98${String(started.getTime()).slice(-8)}`;
  await page.goto(`${visitor}/demo`);
  await expect(page).toHaveTitle("Visit Demo Works");
  await expectAccessible(page);

  await page.keyboard.press("Tab");
  await expect(page.getByRole("radio", { name: "Text message" })).toBeFocused();
  await page.keyboard.press("Tab");
  await page.keyboard.type(number);
  await page.keyboard.press("Enter");

  await expect(page.getByLabel("Code")).toBeFocused();
  await expectAccessible(page);
  const text = await newestMessage(request, `91${number}@sms.localhost`, started);
  await page.keyboard.type(/\b\d{6}\b/.exec(text)![0]);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Contact verified" })).toBeVisible();
  checkConsole();
});

test("an unknown organization gets a page that says so", async ({ page }) => {
  const response = await page.goto(`${visitor}/nowhere`);
  expect(response!.status()).toBe(404);
  await expect(page.getByRole("heading", { name: "No visitor page here" })).toBeVisible();
});
