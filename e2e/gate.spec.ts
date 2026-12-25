import { writeFileSync } from "node:fs";

import {
  chromium,
  expect,
  test,
  type APIRequestContext,
  type Browser,
  type Page,
  type TestInfo,
} from "@playwright/test";

import {
  admin,
  expectAccessible,
  joinAsAdministrator,
  newestMessage,
  pdf,
  pixels,
  reception,
  signIn,
  watchConsole,
} from "./support";

const demo = "gatepass-demo-1";
const wide = { viewport: { width: 1366, height: 768 } };

/** Clocks at the demo location, some minutes from now but still today. */
function soon(minutes: number) {
  const clock = (moment: number) =>
    new Date(moment).toLocaleTimeString("en-GB", {
      timeZone: "Asia/Kolkata",
      hour: "2-digit",
      minute: "2-digit",
    });
  const then = clock(Date.now() + minutes * 60_000);
  return then > clock(Date.now()) ? then : "23:59";
}

/** Registers somebody at the desk who wants to visit now, checks who they are, and has
 * the visit approved. Returns the address in their pass. */
async function arrive(desk: Page, boss: Page, request: APIRequestContext, name: string) {
  const started = new Date();
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
  await desk.goto(`${reception}/visitors/new`);
  await desk.getByLabel("Full name").fill(name);
  await desk.getByLabel("Email").fill(email);
  await desk.getByLabel("Organization (optional)").fill("Blue Tools");
  await desk.getByRole("button", { name: "Register visitor" }).click();

  const dialog = desk.getByRole("dialog");
  await desk.getByRole("button", { name: "Add photo" }).click();
  await dialog.getByRole("button", { name: "Take photo" }).click();
  await dialog.getByRole("button", { name: "Use this photo" }).click();
  await expect(dialog).toBeHidden();
  await desk.getByRole("link", { name: "Start a visit" }).click();
  await desk.getByLabel("Person to meet").fill("asha");
  await desk.getByRole("button", { name: "Asha Menon" }).click();
  await desk.getByLabel("Until").fill(soon(45));
  await desk.getByLabel("Purpose").fill("Pump maintenance");
  await desk.getByRole("button", { name: "Ask for approval" }).click();
  await expect(desk.getByText("Waiting for an answer")).toBeVisible();
  const visit = desk.url();

  await desk.getByRole("link", { name, exact: true }).click();
  await desk.getByRole("button", { name: "Add document" }).click();
  await dialog.getByLabel("Type of document").selectOption("Passport");
  await dialog.getByLabel("File").setInputFiles(pdf("passport.pdf"));
  await dialog.getByRole("button", { name: "Upload" }).click();
  await desk.getByRole("button", { name: "Review Passport" }).click({ timeout: 20_000 });
  await dialog.getByRole("button", { name: "Verify" }).click();
  await expect(dialog).toBeHidden();

  await boss.goto(`${admin}/hosting`);
  const asked = boss
    .getByRole("region", { name: "Waiting for your answer" })
    .getByRole("listitem")
    .filter({ hasText: name });
  await asked.getByRole("button", { name: "Approve" }).click();
  await boss.getByRole("button", { name: "Approve visit" }).click();
  await expect(asked).toBeHidden();
  let link = "";
  await expect(async () => {
    link = /http\S+\/p#\S+/.exec(await newestMessage(request, email, started))![0];
  }).toPass({ timeout: 15_000 });
  return { link, visit };
}

/** A browser whose camera sees the code on a pass. */
async function browserThatSees(browser: Browser, link: string, info: TestInfo) {
  const phone = await browser.newPage({ viewport: { width: 400, height: 900 } });
  await phone.goto(link);
  const code = phone.getByRole("img", { name: "The code to show at the gate" });
  const { data, width, height } = await pixels(code);
  await phone.close();
  const w = 640;
  const h = 480;
  const luma = Buffer.alloc(w * h, 200);
  const top = Math.floor((h - height) / 2);
  const left = Math.floor((w - width) / 2);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      luma[(y + top) * w + x + left] = data[(y * width + x) * 4]! > 128 ? 235 : 16;
    }
  }
  const frame = Buffer.concat([Buffer.from("FRAME\n"), luma, Buffer.alloc((w * h) / 2, 128)]);
  const file = info.outputPath("camera.y4m");
  const head = Buffer.from(`YUV4MPEG2 W${w} H${h} F10:1 Ip A1:1 C420jpeg\n`);
  writeFileSync(file, Buffer.concat([head, ...Array<Buffer>(10).fill(frame)]));
  return chromium.launch({
    ...info.project.use.launchOptions,
    args: [
      "--use-fake-ui-for-media-stream",
      "--use-fake-device-for-media-stream",
      `--use-file-for-fake-video-capture=${file}`,
    ],
  });
}

test("visitors come in and go out", async ({ request, browser }, info) => {
  test.setTimeout(240_000);
  const mark = Date.now();
  const open = async (who: string, path: string, from = browser) => {
    const page = await (await from.newContext(wide)).newPage();
    await page.goto(path);
    await signIn(page, "demo", `${who}@demo.example`, demo);
    await expect(page.getByRole("button", { name: "Sign out" }).first()).toBeVisible();
    return page;
  };
  const desk = await open("reception", reception);
  const checkDesk = watchConsole(desk, /status of (401|422)|ERR_INTERNET_DISCONNECTED/);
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
  const checkConsole = watchConsole(page);
  await page.getByRole("link", { name: "Restrictions" }).click();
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
  checkConsole();
});
