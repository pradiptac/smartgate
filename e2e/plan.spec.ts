import { readFileSync } from "node:fs";

import { expect, test } from "@playwright/test";

import { admin, expectAccessible, joinAsAdministrator, operate, watchConsole } from "./support";

test("an administrator sees the plan, takes out all records, and hears that it ended", async ({
  page,
  request,
}) => {
  test.setTimeout(90_000);
  const slug = await joinAsAdministrator(page, request, { plan: "starter" });
  const checkConsole = watchConsole(page, /status of (401|403)/);
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Plan and data" })
    .click();
  await expect(page.getByRole("heading", { name: "Starter, trial" })).toBeVisible();
  const table = page.getByRole("group", { name: "What you use" });
  await expect(table.getByRole("row", { name: "Active employees 0 50" })).toBeVisible();
  await expect(table.getByRole("row", { name: "Your own pass designs" })).toContainText(
    "Not included",
  );
  await expectAccessible(page);

  await page.getByRole("button", { name: "Prepare a copy" }).click();
  await expect(page.getByText("Being prepared")).toBeVisible();
  const get = page.getByRole("button", { name: /^Download the copy/ });
  await expect(get).toBeVisible({ timeout: 30_000 });
  await expectAccessible(page);
  const waiting = page.waitForEvent("download");
  await get.click();
  const file = await waiting;
  expect(file.suggestedFilename()).toMatch(new RegExp(`^gatepass-${slug}-.*\\.zip$`));
  expect(readFileSync(await file.path(), "latin1")).toContain("visitor_contacts.csv");

  operate("subscription", "-slug", slug, "-status", "suspended");
  await page.goto(`${admin}/organization`);
  await expect(page.getByText("Your subscription has ended.")).toBeVisible();
  await page.getByRole("link", { name: "See what this means" }).click();
  await expect(page.getByText(/Nothing is deleted/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Prepare a copy" })).toBeEnabled();
  await expectAccessible(page);
  checkConsole();
});
