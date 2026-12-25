import { expect, test } from "@playwright/test";

import { admin, expectAccessible, joinAsAdministrator, signIn, watchConsole } from "./support";

test("an administrator sets up gates, types of visit and a role, and reads the log", async ({
  page,
  request,
}) => {
  test.setTimeout(90_000);
  await joinAsAdministrator(page, request);
  const checkConsole = watchConsole(page);
  const menu = page.getByRole("navigation", { name: "Main" });
  const dialog = page.getByRole("dialog");
  const main = page.getByRole("main");

  await menu.getByRole("link", { name: "Gates", exact: true }).click();
  await page.getByRole("button", { name: "Add gate" }).click();
  await dialog.getByRole("button", { name: "Add gate" }).click();
  await expect(dialog.getByRole("textbox", { name: "Name" })).toHaveAttribute(
    "aria-invalid",
    "true",
  );
  await dialog.getByLabel("Name").fill("Side gate");
  await dialog.getByLabel("People can go").selectOption("Only out");
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Add gate" }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole("button", { name: "Edit Side gate" }).click();
  await dialog.getByLabel("Status").selectOption("Closed");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(main.getByText("Only out. Closed")).toBeVisible();
  await expectAccessible(page);

  await menu.getByRole("link", { name: "Devices" }).click();
  await expect(page.getByText(/^No devices yet/)).toBeVisible();
  await expectAccessible(page);

  await menu.getByRole("link", { name: "Settings" }).click();
  await page.getByRole("button", { name: "Add type of visit" }).click();
  await dialog.getByLabel("Name").fill("Delivery");
  await dialog.getByLabel("Visitors need an identity document").uncheck();
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Add type of visit" }).click();
  await expect(main.getByText("No identity document needed")).toBeVisible();
  await expectAccessible(page);

  await menu.getByRole("link", { name: "Roles" }).click();
  await page.getByRole("button", { name: "Add role" }).click();
  await dialog.getByLabel("Name").fill("Facilities");
  await dialog.getByRole("checkbox", { name: "Create and change gates" }).check();
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Add role" }).click();
  await expect(dialog).toBeHidden();
  const role = main.getByRole("listitem").filter({ hasText: "Facilities" });
  await expect(role).toContainText("Made by your organization");
  await role.getByText("What it allows").click();
  await expect(role.getByText(/^Create and change gates/)).toBeVisible();
  await expectAccessible(page);

  await menu.getByRole("link", { name: "Audit log" }).click();
  await expect(main.getByText("created a role")).toBeVisible();
  await page.getByLabel("About").selectOption("Gates");
  await expect(main.getByText("deactivated a gate")).toBeVisible();
  await expect(main.getByText("created a role")).toBeHidden();
  const closed = main.getByRole("listitem").filter({ hasText: "deactivated a gate" });
  await closed.getByText("Details").click();
  await expect(closed.getByText("active, then inactive")).toBeVisible();
  await closed.getByRole("button", { name: "Everything about this item" }).click();
  await expect(main.getByText("created a gate")).toBeVisible();
  await expectAccessible(page);

  // On a phone the navigation waits behind a button.
  await page.setViewportSize({ width: 390, height: 800 });
  await expect(menu).toBeHidden();
  await page.getByRole("button", { name: "Menu" }).click();
  await expectAccessible(page);
  await menu.getByRole("link", { name: "All visits" }).click();
  await expect(menu).toBeHidden();
  await expect(page.getByRole("heading", { name: "Visits" })).toBeVisible();
  checkConsole();
});

test("a page that somebody may not open says so", async ({ page }) => {
  const checkConsole = watchConsole(page);
  const asked: string[] = [];
  page.on("request", (one) => asked.push(new URL(one.url()).pathname));
  await page.goto(`${admin}/audit`);
  await signIn(page, "demo", "asha@demo.example", "gatepass-demo-1");
  await expect(page.getByRole("heading", { name: "You can’t open this page" })).toBeVisible();
  expect(asked).not.toContain("/api/v1/admin/audit-logs");
  await expect(page.getByRole("link", { name: "Audit log" })).toBeHidden();
  await expectAccessible(page);
  checkConsole();
});
