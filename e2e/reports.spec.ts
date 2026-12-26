import { readFileSync } from "node:fs";

import { expect, test } from "@playwright/test";

import {
  admin,
  demo,
  expectAccessible,
  joinAsAdministrator,
  reception,
  signIn,
  watchConsole,
} from "./support";

test("an administrator reads reports and takes one out", async ({ page, request }) => {
  test.setTimeout(60_000);
  await joinAsAdministrator(page, request);
  const checkConsole = watchConsole(page, /status of (401|422)/);
  const menu = page.getByRole("navigation", { name: "Main" });
  await menu.getByRole("link", { name: "Reports" }).click();
  await expect(page.getByText("Nothing to report in this period.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Download PDF" })).toBeHidden();
  await page.getByLabel("Report").selectOption("Audit log");
  const table = page.getByRole("group", { name: "Audit log" });
  await expect(table.getByRole("cell", { name: "Meera Rao" }).first()).toBeVisible();
  await expectAccessible(page);

  for (const [name, start] of [
    ["Excel", "PK"],
    ["CSV", "\ufeffTime (UTC),Who,"],
    ["PDF", "%PDF-"],
  ] as const) {
    const waiting = page.waitForEvent("download");
    await page.getByRole("button", { name: `Download ${name}` }).click();
    const file = await waiting;
    expect(file.suggestedFilename()).toMatch(/^audit-\d{4}-\d\d-\d\d-to-/);
    expect(readFileSync(await file.path(), "utf8").startsWith(start)).toBe(true);
  }

  // A period that is too long says so, and shows nothing old.
  await page.getByLabel("From").fill("2026-01-01");
  await expect(page.getByText("A report covers up to 92 days.")).toBeVisible();
  await expect(table).toBeHidden();
  await expectAccessible(page);

  await page.goto(`${admin}/audit`);
  await expect(page.getByText("took out a report as a file")).toHaveCount(3);
  checkConsole();
});

test("reception reads reports and cannot take them out", async ({ page }) => {
  await page.goto(`${reception}/reports`);
  await signIn(page, "demo", "reception@demo.example", demo);
  const report = page.getByLabel("Report");
  await expect(report).toHaveValue("visits");
  await expect(report.getByRole("option", { name: "Audit log" })).toHaveCount(0);
  await report.selectOption("Visits by person to meet");
  await page
    .getByLabel("From")
    .fill(new Date(Date.now() - 80 * 86_400_000).toISOString().slice(0, 10));
  await expect(page.getByRole("columnheader", { name: "Did not come" })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Download/ })).toHaveCount(0);
  await expectAccessible(page);
});
