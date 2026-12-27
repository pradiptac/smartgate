import { expect, test, type Browser } from "@playwright/test";

import {
  admin,
  arrive,
  browserThatSees,
  giveCamera,
  demo,
  expectAccessible,
  joinAsAdministrator,
  reception,
  signIn,
  watchConsole,
  wide,
  openPage,
} from "./support";

test("visitors come in and go out", async ({ request, browser }, info) => {
  test.setTimeout(240_000);
  const mark = Date.now();
  const open = async (who: string, path: string, from: Pick<Browser, "newContext"> = browser) => {
    const context = await from.newContext(wide);
    if (from === browser) await giveCamera(context);
    const page = await context.newPage();
    await page.goto(path);
    await signIn(page, "demo", `${who}@demo.example`, demo);
    await expect(page.getByRole("button", { name: "Sign out" }).first()).toBeVisible();
    return page;
  };
  const desk = await open("reception", reception);
  const checkDesk = watchConsole(
    desk,
    /status of (401|422)|ERR_INTERNET_DISCONNECTED|WebKit encountered an internal error/,
  );
  const boss = await open("asha", `${admin}/hosting`);
  const first = { name: `Meera Nair ${mark}` };
  const second = { name: `Vikram Rao ${mark}` };
  const [one, two] = await Promise.all([
    arrive(desk, boss, request, first.name),
    arrive(
      await open("reception", reception),
      await open("asha", `${admin}/hosting`),
      request,
      second.name,
    ),
  ]);

  // A browser scans only after a supervisor has approved it, and then goes on by itself.
  const seeing = await browserThatSees(browser, one.link, info);
  const guard = await open("security", `${reception}/gate`, seeing);
  const checkGuard = watchConsole(guard);
  const device = `Main gate laptop ${mark}`;
  await expect(guard.getByRole("heading", { name: /^Set up this browser/ })).toBeVisible();
  await guard.getByRole("button", { name: "Ask for approval" }).click();
  await expect(guard.getByLabel("Name of this device")).toHaveAttribute("aria-invalid", "true");
  await guard.getByLabel("Name of this device").fill(device);
  await expectAccessible(guard);
  await guard.getByRole("button", { name: "Ask for approval" }).click();
  await expect(guard.getByRole("heading", { name: "Waiting for approval" })).toBeVisible();
  const lead = await open("supervisor", `${reception}/gate/devices`);
  const checkLead = watchConsole(lead);
  const row = lead.getByRole("listitem").filter({ hasText: device });
  await expect(row.getByText("Waits for approval")).toBeVisible();
  await expectAccessible(lead);
  await row.getByRole("button", { name: "Approve" }).click();
  await expectAccessible(lead);
  await lead.getByRole("button", { name: "Approve device" }).click();
  await expect(row.getByText("Approved")).toBeVisible();

  // The camera reads the pass. That alone lets nobody in.
  const reader = guard.getByLabel("Code reader");
  await expect(reader).toBeFocused({ timeout: 15_000 });
  await expectAccessible(guard);
  await guard.getByRole("button", { name: "Use camera" }).click();
  const result = guard.getByRole("region", { name: "Result of the scan" });
  await expect(result.getByRole("heading", { name: "Pass is valid" })).toBeVisible({
    timeout: 15_000,
  });
  await expect(result.getByText(first.name)).toBeVisible();
  await expect(result.getByText("Asha Menon")).toBeVisible();
  await expect
    .poll(() => result.locator("img").evaluate((img: HTMLImageElement) => img.naturalWidth))
    .toBeGreaterThan(100);
  await expectAccessible(guard);
  await expect(reader).toBeFocused();
  // On a phone the decision is on the screen without scrolling.
  await result.getByRole("button", { name: "Do not let in" }).click();
  await guard.setViewportSize({ width: 390, height: 844 });
  const letIn = result.getByRole("button", { name: "Let in", exact: true });
  await expect(letIn).toBeInViewport({ ratio: 1, timeout: 15_000 });
  await expect(result.getByRole("heading", { name: "Pass is valid" })).toBeInViewport();
  await expect(reader).toBeFocused();
  await guard.setViewportSize(wide.viewport);
  await letIn.click();
  await expect(result.getByRole("heading", { name: `${first.name} is in` })).toBeVisible();
  await expectAccessible(guard);
  await expect(reader).toBeFocused();
  await guard.getByRole("button", { name: "Turn off camera" }).click();

  // A code reader types the code and presses Enter. The code does not stay on the screen.
  await reader.pressSequentially("https://example.com/not-a-pass");
  await reader.press("Enter");
  await expect(result.getByRole("heading", { name: "Unknown code" })).toBeVisible();
  await expect(reader).toHaveValue("");
  await expectAccessible(guard);
  await reader.fill(two.link);
  await reader.press("Enter");
  await expect(result.getByText(second.name)).toBeVisible();
  await result.getByRole("button", { name: "Let in", exact: true }).click();
  await expect(result.getByRole("heading", { name: `${second.name} is in` })).toBeVisible();

  // Reception sees both, and the register for an evacuation says how old it is.
  await desk.getByRole("link", { name: "Today" }).click();
  const now = desk.getByRole("region", { name: "Inside now" });
  await expect(now.getByText(first.name)).toBeVisible();
  await expect(now.getByText(second.name)).toBeVisible();
  await expect(desk.getByText(/arrived in the last 4 weeks/)).toBeVisible();
  await expect(now.getByRole("button", { name: /Record exit/ })).toHaveCount(0);
  await expectAccessible(desk);
  await desk.getByRole("link", { name: "Emergency register" }).click();
  await expect(desk.getByRole("row").filter({ hasText: first.name })).toContainText("Asha Menon");
  await expectAccessible(desk);
  await desk.context().setOffline(true);
  await expect(desk.getByRole("alert").filter({ hasText: "no longer up to date" })).toBeVisible({
    timeout: 45_000,
  });
  await expect(desk.getByText(first.name)).toBeVisible();
  await desk.context().setOffline(false);

  // The setting is still on coming in. One press corrects it.
  await reader.fill(one.link);
  await reader.press("Enter");
  await expect(result.getByRole("heading", { name: "Already used" })).toBeVisible();
  await result.getByRole("button", { name: "They are going out" }).click();
  await expect(result.getByRole("heading", { name: "May leave" })).toBeVisible();
  await expect(guard.getByRole("radio", { name: "Going out" })).toBeChecked();
  await result.getByRole("button", { name: "Let out" }).click();
  await expect(result.getByRole("heading", { name: `${first.name} has left` })).toBeVisible();
  await desk.goto(one.visit);
  await expect(desk.getByText("Completed").first()).toBeVisible();
  await expect(desk.getByText(/^Came in .*, left /)).toBeVisible();
  await expect(desk.getByRole("button", { name: "Cancel visit" })).toBeHidden();
  await expectAccessible(desk);

  // Somebody left without a scan. Only a supervisor records that, and says why.
  await lead.getByRole("link", { name: "Today" }).click();
  await lead.getByRole("button", { name: `Record exit of ${second.name}` }).click();
  await lead.getByRole("button", { name: "Record exit", exact: true }).click();
  await expect(lead.getByLabel(/^How do you know/)).toHaveAttribute("aria-invalid", "true");
  await lead.getByLabel(/^How do you know/).fill("Left with the group, phone was empty");
  await expectAccessible(lead);
  await lead.getByRole("button", { name: "Record exit", exact: true }).click();
  await expect(lead.getByRole("dialog")).toBeHidden();
  await expect(lead.getByText(second.name)).toBeHidden();
  await lead.goto(`${reception}/gate/activity?type=manual_exception`);
  await expect(
    lead
      .getByRole("listitem")
      .filter({ hasText: second.name })
      .getByText(/phone was empty/),
  ).toBeVisible();
  await expectAccessible(lead);

  // A revoked device stops at once.
  await lead.goto(`${reception}/gate/devices`);
  await row.getByRole("button", { name: "Revoke" }).click();
  await lead.getByRole("button", { name: "Revoke device" }).click();
  await expect(row).toBeHidden();
  await expect(guard.getByRole("heading", { name: "Sign in" })).toBeVisible({ timeout: 15_000 });
  checkDesk();
  checkGuard();
  checkLead();
  await seeing.close();
});

test("a supervisor lets somebody in without a scan, but not without a valid pass", async ({
  page,
}) => {
  const device = `Supervisor ${Date.now()}`;
  await page.goto(`${reception}/gate`);
  await signIn(page, "demo", "supervisor@demo.example", demo);
  await page.getByLabel("Name of this device").fill(device);
  await page.getByRole("button", { name: "Ask for approval" }).click();
  await page.getByRole("link", { name: "Open devices" }).click();
  const row = page.getByRole("listitem").filter({ hasText: device });
  await row.getByRole("button", { name: "Approve" }).click();
  await page.getByRole("button", { name: "Approve device" }).click();
  await page.getByRole("link", { name: "Scan passes" }).click();
  await page.getByRole("button", { name: "No code to scan" }).click();
  await page.getByRole("button", { name: "Check pass" }).click();
  await expect(page.getByText("Enter the number of the pass.")).toBeVisible();
  await expect(page.getByText("Enter a reason.")).toBeVisible();
  await expectAccessible(page);
  await page.getByLabel("Number of the pass").fill("AAAA-2222");
  await page.getByLabel("Why can't the code be scanned?").fill("Broken phone");
  await page.getByRole("button", { name: "Check pass" }).click();
  await expect(page.getByRole("heading", { name: "Unknown code" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Let in", exact: true })).toBeHidden();

  // The browser stays registered after signing out, and the next guard finds it ready.
  await page.getByRole("button", { name: "Sign out" }).click();
  await signIn(page, "demo", "security@demo.example", demo);
  await expect(page.getByLabel("Code reader")).toBeVisible();
  await expect(page.getByRole("button", { name: "No code to scan" })).toBeHidden();
});

test("an administrator keeps the restriction list", async ({ page, request }) => {
  test.setTimeout(90_000);
  await joinAsAdministrator(page, request);
  const checkConsole = watchConsole(page, /status of (401|409|422)/);
  await openPage(page, "Visits", "Restrictions");
  await expect(page.getByText("Nobody is on the list.")).toBeVisible();
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Add restriction" }).click();
  await dialog.getByRole("button", { name: "Add restriction" }).click();
  await expect(dialog.getByLabel("Mobile number or email")).toHaveAttribute("aria-invalid", "true");
  await dialog.getByLabel("Mobile number or email").fill("trouble@example.com");
  await dialog.getByLabel("Reason").fill("Threatened staff");
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Add restriction" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("There was no pass to withdraw.")).toBeVisible();
  await expect(page.getByText("t•••@example.com", { exact: true })).toBeVisible();
  await expect(page.getByText("Not allowed in")).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: /^Lift/ }).click();
  await dialog.getByRole("button", { name: "Lift restriction" }).click();
  await expect(page.getByText("Nobody is on the list.")).toBeVisible();
  await page.getByLabel("Show past entries").check();
  await expect(page.getByText(/lifted by Meera Rao/)).toBeVisible();
  await expectAccessible(page);

  // Somebody who has been here before is restricted on their own page.
  await page.goto(`${reception}/visitors/new`);
  await page.getByLabel("Full name").fill("Dev Kapoor");
  await page.getByLabel("Email").fill("dev@example.com");
  await page.getByRole("button", { name: "Register visitor" }).click();
  await expect(page.getByRole("link", { name: "Start a visit" })).toBeVisible();
  await page.getByRole("button", { name: "Add restriction" }).click();
  await dialog.getByLabel("Reason").fill("Took tools");
  await dialog.getByRole("button", { name: "Add restriction" }).click();
  await expect(page.getByText(/They can't book or come in/)).toBeVisible();
  await expect(page.getByRole("link", { name: "Start a visit" })).toBeHidden();
  await expectAccessible(page);

  // Their details can go once they are off the list.
  await page.getByRole("button", { name: "Delete details" }).click();
  await dialog.getByRole("button", { name: "Delete details" }).click();
  await expect(dialog.getByRole("alert")).toContainText("on the restriction list");
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Keep them" }).click();
  await page.getByRole("button", { name: /^Lift/ }).click();
  await dialog.getByRole("button", { name: "Lift restriction" }).click();
  await expect(page.getByText(/They can't book or come in/)).toBeHidden();
  await page.getByRole("button", { name: "Delete details" }).click();
  await dialog.getByRole("button", { name: "Delete details" }).click();
  await expect(page).toHaveURL(`${reception}/visitors`);
  await expect(page.getByText("Dev Kapoor")).toBeHidden();
  checkConsole();
});
