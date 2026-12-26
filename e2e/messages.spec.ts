import { expect, test } from "@playwright/test";

import { expectAccessible, joinAsAdministrator, newestMessage, watchConsole } from "./support";

test("an administrator writes messages, sends an alert and sees what went out", async ({
  page,
  request,
}) => {
  test.setTimeout(90_000);
  const slug = await joinAsAdministrator(page, request);
  const email = `admin@${slug}.example`;
  const checkConsole = watchConsole(page);
  const menu = page.getByRole("navigation", { name: "Main" });
  const dialog = page.getByRole("dialog");
  const main = page.getByRole("main");

  await menu.getByRole("link", { name: "Messages" }).click();
  await expect(main.getByText("Password link")).toBeVisible();
  await expect(main.getByText("By email")).toBeVisible();
  await expectAccessible(page);
  await page.getByLabel("Outcome").selectOption("Not sent");
  await expect(main.getByText("There is no such message.")).toBeVisible();

  // A text shows as people get it, and an unknown placeholder is not accepted.
  await page.getByRole("link", { name: "Change what they say" }).click();
  await expect(page.getByRole("heading", { name: "To visitors" })).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: "Email: Visit approved" }).click();
  await dialog.getByLabel("Text", { exact: true }).fill("{host} expects {name}.");
  await dialog.getByRole("button", { name: "Save text" }).click();
  await expect(dialog.getByText("{name} is not a placeholder of this message.")).toBeVisible();
  await dialog.getByLabel("Text", { exact: true }).fill("{host} expects {visitor}.");
  await expect(dialog.getByText("Asha Menon expects Meera Nair.")).toBeVisible();
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Save text" }).click();
  await expect(dialog).toBeHidden();
  await expect(main.getByText("Asha Menon expects Meera Nair.")).toBeVisible();
  await page.getByRole("button", { name: "Email: Visit approved, changed" }).click();
  await dialog.getByRole("button", { name: "Use the usual text" }).click();
  await expect(main.getByText("Your visit to Asha Menon is approved.")).toBeVisible();

  // An alert reaches the inbox, the mail and every page.
  const before = new Date();
  await menu.getByRole("link", { name: "Emergency register" }).click();
  await page.getByRole("button", { name: "Send alert" }).click();
  await dialog.getByLabel("What to do").fill("");
  await dialog.getByRole("button", { name: "Send alert" }).click();
  await expect(dialog.getByLabel("What to do")).toHaveAttribute("aria-invalid", "true");
  await dialog.getByLabel("What to do").fill("Leave by the east stairs.");
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Send alert" }).click();
  await expect(page.getByText("Alert sent to 1 employee and 0 visitors.")).toBeVisible();
  await expect(main.getByText("Leave by the east stairs.")).toBeVisible();
  await expectAccessible(page);
  expect(await newestMessage(request, email, before)).toContain("Leave by the east stairs.");
  const banner = page.getByRole("alert").filter({ hasText: "Leave by the east stairs." });
  await expect(banner).toBeVisible({ timeout: 45_000 });
  await expect(menu.getByRole("link", { name: "Notifications 1 new" })).toBeVisible();
  await expectAccessible(page);
  await banner.getByRole("link", { name: "Open notifications" }).click();
  await expect(main.getByText(/^Emergency at /)).toBeVisible();
  await expect(banner).toBeHidden();
  await expectAccessible(page);

  await menu.getByRole("link", { name: "Audit log" }).click();
  await expect(main.getByText("sent an emergency alert")).toBeVisible();
  await expect(main.getByText("changed what a message says").first()).toBeVisible();
  checkConsole();
});
