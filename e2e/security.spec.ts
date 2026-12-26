import { devices, expect, test } from "@playwright/test";

import {
  admin,
  arrive,
  browserThatSees,
  demo,
  expectAccessible,
  expectHindi,
  reception,
  securityApp,
  signIn,
  watchConsole,
  wide,
} from "./support";

const jsqr = require.resolve("jsqr");

/** Phones read codes themselves. This browser learns it from the library of the web apps. */
function readCodes() {
  const read = (globalThis as unknown as { jsQR: typeof import("jsqr").default }).jsQR;
  Object.assign(globalThis, {
    BarcodeDetector: class {
      async detect(image: ImageBitmap) {
        const { width, height } = image;
        const context = new OffscreenCanvas(width, height).getContext("2d")!;
        context.drawImage(image, 0, 0);
        const code = read(context.getImageData(0, 0, width, height).data, width, height);
        const boundingBox = { x: 0, y: 0, width, height };
        return code ? [{ format: "qr_code", rawValue: code.data, boundingBox }] : [];
      }
    },
  });
}

test("a guard checks a visitor in and out with a registered phone", async ({
  request,
  browser,
}, info) => {
  test.setTimeout(180_000);
  const mark = Date.now();
  const name = `Meera Nair ${mark}`;
  const phoneName = `Gate phone ${mark}`;
  const open = async (who: string, path: string) => {
    const page = await (await browser.newContext(wide)).newPage();
    await page.goto(path);
    await signIn(page, "demo", `${who}@demo.example`, demo);
    await expect(page.getByRole("button", { name: "Sign out" }).first()).toBeVisible();
    return page;
  };
  const [desk, boss, lead] = await Promise.all([
    open("reception", reception),
    open("asha", `${admin}/hosting`),
    open("supervisor", `${reception}/gate/devices`),
  ]);
  const { link } = await arrive(desk, boss, request, name);

  // The phone has to be registered and approved before it scans.
  const seeing = await browserThatSees(browser, link, info);
  // Browsers differ in whether they ask for a simulated camera, so this one may use it.
  const pixel = { ...devices["Pixel 7"], permissions: ["camera"] };
  const phone = await (await seeing.newContext(pixel)).newPage();
  await phone.addInitScript({ path: jsqr });
  await phone.addInitScript(readCodes);
  const checkConsole = watchConsole(phone, /status of (401|422)|ERR_INTERNET_DISCONNECTED/);
  const heading = (text: string | RegExp) => phone.getByRole("heading", { name: text });
  const press = (text: string) => phone.getByRole("button", { name: text, exact: true }).click();
  await phone.goto(securityApp);
  await signIn(phone, "demo", "security@demo.example", demo);
  await expect(heading("Register this phone")).toBeVisible();
  await press("Ask for approval");
  await expect(phone.getByText("Give this phone a name.")).toBeVisible();
  await expectAccessible(phone);
  await phone.getByLabel("Name of this phone").fill(phoneName);
  await press("Ask for approval");
  await expect(heading("Waiting for approval")).toBeVisible();
  const row = lead.getByRole("listitem").filter({ hasText: phoneName });
  await row.getByRole("button", { name: "Approve" }).click({ timeout: 20_000 });
  await lead.getByRole("button", { name: "Approve device" }).click();

  // The screen goes on by itself, and the camera reads the pass. That alone lets nobody in.
  await expect(heading("Pass is valid")).toBeVisible({ timeout: 20_000 });
  await expect(phone.getByText(name)).toBeVisible();
  await expect
    .poll(() => phone.locator("img").evaluate((img: HTMLImageElement) => img.naturalWidth))
    .toBeGreaterThan(100);
  await expectAccessible(phone);
  expect(phone.url()).toBe(`${securityApp}/decision`);
  await expect(phone.getByRole("button", { name: "Let in", exact: true })).toBeInViewport();
  await press("Do not let in");
  await expect(phone.getByText("Hold the code in front of the camera")).toBeVisible();
  await expect(phone.getByRole("radio", { name: "Coming in" })).toBeChecked();
  await expectAccessible(phone);
  // The code is still in view, but one look at it counts once.
  await phone.waitForTimeout(3_000);
  await expect(heading("Pass is valid")).toBeHidden();
  await phone.getByRole("link", { name: "Inside", exact: true }).click();
  await expect(phone.getByText(name)).toBeHidden();
  await phone.getByRole("link", { name: "Gate", exact: true }).click();

  // Choosing a direction starts anew. Without a connection the decision waits.
  await phone.getByRole("radio", { name: "Going out" }).click();
  await expect(heading("Not inside")).toBeVisible({ timeout: 15_000 });
  await expectAccessible(phone);
  await press("They are coming in");
  await expect(heading("Pass is valid")).toBeVisible();
  await phone.context().setOffline(true);
  await press("Let in");
  await expect(phone.getByText(/can't be reached/)).toBeVisible();
  await phone.context().setOffline(false);
  await press("Let in");
  await expect(heading(`${name} is in`)).toBeVisible();
  await expectAccessible(phone);
  await press("Scan the next");

  await phone.getByRole("link", { name: "Inside", exact: true }).click();
  await expect(phone.getByText(name).filter({ visible: true })).toBeVisible();
  await expectAccessible(phone);
  await phone.getByRole("link", { name: "Emergency", exact: true }).click();
  await expect(phone.getByText(name).filter({ visible: true })).toBeVisible();
  await expect(phone.getByText(/Employees are not on this list/)).toBeVisible();
  await expectAccessible(phone);

  await phone.getByRole("link", { name: "Gate", exact: true }).click();
  await phone.getByRole("radio", { name: "Going out" }).click();
  await expect(heading("May leave")).toBeVisible({ timeout: 15_000 });
  await press("Let out");
  await expect(heading(`${name} has left`)).toBeVisible();
  await press("Scan the next");
  await phone.getByRole("link", { name: "Activity", exact: true }).click();
  await phone.getByRole("radio", { name: "Went out" }).click();
  await expect(phone.getByText(name).filter({ visible: true }).first()).toBeVisible();
  await expectAccessible(phone);

  // A locked phone shows nothing, and a revoked one is out at once.
  await phone.getByRole("link", { name: "Profile", exact: true }).click();
  await expect(phone.getByText("Approved for scanning")).toBeVisible();
  await expectAccessible(phone);
  await press("Lock now");
  await expect(heading("Locked")).toBeVisible();
  await expect(phone.getByRole("link", { name: "Gate", exact: true })).toBeHidden();
  await expectAccessible(phone);
  await press("Sign in again");
  await signIn(phone, "demo", "security@demo.example", demo);
  await expect(phone.getByRole("radio", { name: "Coming in" })).toBeVisible();
  await row.getByRole("button", { name: "Revoke" }).click();
  await lead.getByRole("button", { name: "Revoke device" }).click();
  await expect(heading("Sign in")).toBeVisible({ timeout: 15_000 });
  checkConsole();
  await seeing.close();
});

test("a guard works in Hindi", async ({ page }) => {
  const checkConsole = watchConsole(page);
  await page.goto(securityApp);
  await page.getByRole("radio", { name: "हिन्दी" }).click();
  await expectHindi(page, ["GatePass Security", "Language"]);
  await expectAccessible(page);
  await page.getByLabel("संस्था की आईडी").fill("demo");
  await page.getByLabel("ईमेल या मोबाइल नंबर").fill("security@demo.example");
  await page.getByLabel("पासवर्ड").fill(demo);
  await page.getByRole("button", { name: "साइन इन करें" }).click();
  await expect(page.getByRole("heading", { name: "यह फ़ोन रजिस्टर करें" })).toBeVisible();
  await page.getByRole("button", { name: "मंज़ूरी माँगें" }).click();
  await expect(page.getByText("इस फ़ोन को एक नाम दें।")).toBeVisible();
  await expectHindi(page);
  await expectAccessible(page);
  await page.getByRole("link", { name: "प्रोफ़ाइल", exact: true }).click();
  await expect(page.getByText("रजिस्टर नहीं है")).toBeVisible();
  await expectAccessible(page);
  checkConsole();
});
