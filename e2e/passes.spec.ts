import { readFileSync } from "node:fs";

import { devices, expect, test, type Page } from "@playwright/test";

import {
  admin,
  dayAhead,
  expectAccessible,
  joinAsAdministrator,
  newestMessage,
  reception,
  scan,
  signIn,
  visitor,
  watchConsole,
} from "./support";

async function saved(page: Page, action: () => Promise<void>) {
  const waiting = page.waitForEvent("download");
  await action();
  const file = await waiting;
  expect(
    readFileSync(await file.path())
      .subarray(0, 5)
      .toString(),
  ).toBe("%PDF-");
  return file.suggestedFilename();
}

test("a visitor gets a pass, and reception replaces and withdraws it", async ({
  page: host,
  request,
  browser,
}) => {
  test.setTimeout(120_000);
  const started = new Date();
  const mark = started.getTime();
  const name = `Imran Sheikh ${mark}`;
  const email = `imran-${mark}@example.com`;
  await host.goto(`${admin}/hosting/new`);
  await signIn(host, "demo", "asha@demo.example", "gatepass-demo-1");
  await host.getByLabel("Visitor’s full name").fill(name);
  await host.getByLabel("Email").fill(email);
  await host.getByLabel("Day").fill(dayAhead(3));
  await host.getByLabel("From").fill("09:30");
  await host.getByLabel("Until").fill("10:15");
  await host.getByLabel("Purpose").fill("Contract review");
  await host.getByRole("button", { name: "Send invitation" }).click();
  await expect(host).toHaveURL(`${admin}/hosting`);

  const phone = await browser.newContext({ ...devices["Pixel 7"], acceptDownloads: true });
  const guest = await phone.newPage();
  const checkGuest = watchConsole(guest);
  const invitation = await newestMessage(request, email, started);
  const link = /http\S+\/p#\S+/.exec(invitation)![0];
  await guest.goto(/http\S+\/booking#\S+/.exec(invitation)![0]);
  await guest.getByRole("link", { name: "Open your pass" }).click();
  await expect(guest).toHaveURL(link);
  await expect(guest.getByRole("heading", { name })).toBeVisible();
  await expect(guest.getByRole("status")).toContainText("Go to reception first");
  await expectAccessible(guest);
  const code = guest.getByRole("img", { name: "The code to show at the gate" });
  expect(await scan(code)).toBe(link);
  const number = await guest.getByText(/^[2-9A-Z]{4}-[2-9A-Z]{4}$/).innerText();
  expect(await saved(guest, () => guest.getByRole("link", { name: "Save as PDF" }).click())).toBe(
    `visitor-pass-${number}.pdf`,
  );

  const front = await browser.newContext({ viewport: { width: 1366, height: 768 } });
  const desk = await front.newPage();
  const checkDesk = watchConsole(desk);
  await desk.goto(`${reception}/passes`);
  await signIn(desk, "demo", "reception@demo.example", "gatepass-demo-1");
  await desk.getByLabel("Number of the pass or name of the visitor").fill(number.toLowerCase());
  await expect(desk.getByRole("main").getByRole("listitem")).toHaveCount(1);
  await expectAccessible(desk);
  await desk.getByRole("link", { name }).click();
  const passes = desk.getByRole("region", { name: "Passes" });
  await expect(passes.getByText("Needs an identity check")).toBeVisible();
  // No card before somebody has checked who it is.
  await expect(passes.getByRole("button", { name: /Download card/ })).toBeHidden();
  expect(
    await saved(desk, () => passes.getByRole("button", { name: /Download pass/ }).click()),
  ).toBe(`visitor-pass-${number}.pdf`);
  await passes.getByText("History of the pass").click();
  await expect(passes.getByText("Issued by Asha Menon")).toBeVisible();
  await expect(passes.getByText("Printed by Ravi Iyer")).toBeVisible();
  await expectAccessible(desk);

  const replaced = new Date();
  await passes.getByRole("button", { name: /Replace pass/ }).click();
  await expectAccessible(desk);
  await desk.getByLabel("Reason").fill("Sent to the wrong address");
  await desk.getByRole("button", { name: "Issue new pass" }).click();
  await expect(desk.getByRole("dialog")).toBeHidden();
  await expect(passes.getByText(number, { exact: true })).toBeHidden();

  // The old code is dead and names nobody. The new one came in a message.
  await guest.reload();
  await expect(guest.getByRole("heading", { name: "This pass is no longer valid" })).toBeVisible();
  await expect(guest.getByText("A newer pass has replaced it.")).toBeVisible();
  await expect(guest.getByText(name)).toBeHidden();
  await expect(code).toBeHidden();
  await expectAccessible(guest);
  const message = await newestMessage(request, email, replaced);
  const next = /http\S+\/p#\S+/.exec(message)![0];
  expect(next).not.toBe(link);
  await guest.goto(next);
  await expect(guest.getByRole("heading", { name })).toBeVisible();
  expect(await scan(code)).toBe(next);

  await passes.getByRole("button", { name: /Withdraw pass/ }).click();
  await desk.getByLabel("Reason").fill("Visitor called");
  await desk.getByRole("dialog").getByRole("button", { name: "Withdraw pass" }).click();
  await expect(passes.getByRole("button", { name: /Issue new pass/ })).toBeVisible();
  await guest.reload();
  await expect(guest.getByText(/It was withdrawn/)).toBeVisible();
  await expect(guest.getByText("Visitor called")).toBeHidden();
  await phone.close();
  await front.close();
  checkGuest();
  checkDesk();
});

test("a pass link that was cut off says so", async ({ page }) => {
  for (const wrong of ["/p", "/p#x"]) {
    await page.goto("about:blank");
    await page.goto(visitor + wrong);
    await expect(page.getByRole("heading", { name: "This pass does not exist" })).toBeVisible();
  }
  await expectAccessible(page);
});

test("an administrator designs a card", async ({ page, request }) => {
  test.setTimeout(90_000);
  await joinAsAdministrator(page, request);
  const checkConsole = watchConsole(page);
  await page.goto(`${admin}/passes`);
  const example = page.getByRole("img", { name: /Example of a visitor card/ });
  await expect(example).toHaveCount(1);
  await expect(page.getByText("New passes use this design.")).toBeVisible();
  await expect(page.getByText("No passes yet.")).toBeVisible();
  await expectAccessible(page);

  await page.getByRole("button", { name: "Add design" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Save design" }).click();
  await expect(dialog.getByText("Enter a name.")).toBeVisible();
  await dialog.getByLabel("Name", { exact: true }).fill("Contractors");
  const preview = dialog.getByRole("img");
  const before = await preview.getAttribute("src");
  await dialog.getByLabel("Heading").fill("Contractor");
  await dialog.getByLabel("Use another colour").check();
  await dialog.getByLabel("Colour of the band").fill("#7a1f5c");
  await expect(preview).not.toHaveAttribute("src", before!);
  await dialog.getByLabel("Department").check();
  await dialog.getByLabel("Location").check();
  await dialog.getByRole("button", { name: "Save design" }).click();
  await expect(dialog.getByText(/Choose at most 4/)).toBeVisible();
  await dialog.getByLabel("Location").uncheck();
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Save design" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("heading", { name: "Contractors" })).toBeVisible();
  await expect(example).toHaveCount(2);

  await page.getByRole("button", { name: "Edit Contractors" }).click();
  await expect(dialog.getByLabel("Heading")).toHaveValue("Contractor");
  await dialog.getByRole("button", { name: "Delete design" }).click();
  await dialog.getByRole("button", { name: "Delete design" }).click();
  await expect(page.getByRole("heading", { name: "Contractors", exact: true })).toBeHidden();

  await page.getByLabel("Minutes after the visit ends").fill("2000");
  await page.getByRole("button", { name: "Save times" }).click();
  await expect(page.getByText("Enter a number of minutes from 0 to 1440.")).toBeVisible();
  await page.getByLabel("Minutes after the visit ends").fill("15");
  await page.getByRole("button", { name: "Save times" }).click();
  await expect(page.getByText(/^Saved\./)).toBeVisible();
  await expectAccessible(page);
  checkConsole();
});
