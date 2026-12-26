import { expect, test } from "@playwright/test";

import {
  admin,
  expectAccessible,
  joinAsAdministrator,
  newestMessage,
  reception,
  watchConsole,
} from "./support";

test("people sign in with their company account", async ({ page, request, browser }) => {
  test.setTimeout(90_000);
  const slug = await joinAsAdministrator(page, request);
  const checkConsole = watchConsole(page);
  const main = page.getByRole("main");

  await page.goto(`${admin}/settings`);
  const section = main.getByRole("region", { name: "Company accounts" });
  await expect(section.getByText(`${reception}/company-sign-in`)).toBeVisible();
  await section.getByLabel("Directory (tenant) ID").fill("common");
  await section.getByRole("button", { name: "Turn on company accounts" }).click();
  await expect(section.getByText(/^Enter the directory/)).toBeVisible();
  await section.getByLabel("Directory (tenant) ID").fill("1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed");
  await section.getByLabel("Application (client) ID").fill("gatepass");
  await section.getByLabel("Client secret").fill("only-for-tests");
  await section.getByRole("button", { name: "Turn on company accounts" }).click();
  await expect(section.getByText(/^Saved\. Sign out and try it/)).toBeVisible();
  await expect(section.getByLabel("Client secret")).toHaveValue("");
  await expectAccessible(page);

  const email = `asha@${slug}.example`;
  const invited = new Date();
  await page.goto(`${admin}/employees/new`);
  await page.getByLabel("Full name").fill("Asha Menon");
  await page.getByLabel("Work email").fill(email);
  await page.getByLabel(/invitation/i).check();
  await page.getByRole("button", { name: "Add employee" }).click();
  await expect(page.getByRole("heading", { name: "Asha Menon" })).toBeVisible();
  await newestMessage(request, email, invited);

  // Asha never chooses a password.
  const theirs = await browser.newContext();
  const desk = await theirs.newPage();
  const checkDesk = watchConsole(desk, /status of (401|403)/);
  async function useCompanyAccount(account: string) {
    await desk.goto(reception);
    await desk.getByLabel("Organization ID").fill(slug);
    await desk.getByRole("button", { name: "Use your company account" }).click();
    await desk.getByLabel("Work account").fill(account);
    await desk.getByRole("button", { name: "Next" }).click();
  }
  await useCompanyAccount(`nobody@${slug}.example`);
  await expect(desk.getByText(/does not open an account here/)).toBeVisible();
  await expect(desk).toHaveURL(`${reception}/company-sign-in`);
  await expectAccessible(desk);
  await desk.getByRole("link", { name: "Back to sign in" }).click();
  await expect(desk.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await expectAccessible(desk);

  await useCompanyAccount(email);
  await expect(desk).toHaveURL(`${reception}/`);
  await desk.goto(`${reception}/account`);
  await expect(desk.getByRole("heading", { name: "Asha Menon" })).toBeVisible();

  await page.reload();
  await expect(main.getByText("Signs in with a company account.")).toBeVisible();
  await expectAccessible(page);
  await main.getByRole("button", { name: "Change the company account" }).click();
  await expectAccessible(page);
  await page.getByRole("button", { name: "Allow another account" }).click();
  await expect(main.getByText("Signs in with a company account.")).toBeHidden();
  await desk.reload();
  await expect(desk.getByRole("heading", { name: "Sign in" })).toBeVisible();

  await page.goto(`${admin}/audit`);
  await expect(main.getByText("used their company account for the first time")).toBeVisible();
  await theirs.close();
  checkDesk();
  checkConsole();
});
