import { expect, test, type Page } from "@playwright/test";

import { expectAccessible, newestMessage, reception, signIn, watchConsole } from "./support";

const pdf = (name: string, text = "") => ({
  name,
  mimeType: "application/pdf",
  buffer: Buffer.from(`%PDF-1.4\n${text}\n%%EOF\n`),
});

// The harmless text that every scanner reports, attached to a PDF. It is in two halves, so
// that no scanner reports this repository.
const testVirus = [
  "1 0 obj << /Type /EmbeddedFile /Length 68 >>",
  "stream",
  String.raw`X5O!P%@AP[4\PZX54(P^)7CC)7}$` + "EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*",
  "endstream endobj",
].join("\n");

async function upload(page: Page, file: ReturnType<typeof pdf>, type?: string) {
  const dialog = page.getByRole("dialog");
  if (type) await dialog.getByLabel("Type of document").selectOption(type);
  await dialog.getByLabel("File").setInputFiles(file);
  await dialog.getByRole("button", { name: "Upload" }).click();
  await expect(dialog).toBeHidden();
}

test("reception registers a visitor and reviews their documents", async ({ page, request }) => {
  test.setTimeout(90_000);
  const checkConsole = watchConsole(page);
  const started = new Date();
  const mark = `${started.getTime()}${Math.floor(Math.random() * 1000)}`;
  const name = `Kabir Sen ${mark}`;
  const email = `kabir-${mark}@example.com`;
  await page.goto(`${reception}/visitors`);
  await signIn(page, "demo", "reception@demo.example", "gatepass-demo-1");
  await expect(page.getByRole("heading", { name: "Visitors" })).toBeVisible();
  await page.getByRole("link", { name: "Register visitor" }).click();

  // What is missing is said next to its field.
  await page.getByLabel("Full name").fill(name);
  await page.getByRole("button", { name: "Register visitor" }).click();
  await expect(page.getByLabel("Mobile number")).toHaveAttribute("aria-invalid", "true");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Organization (optional)").fill("Sen Tools");
  await expectAccessible(page);
  await page.getByRole("button", { name: "Register visitor" }).click();
  await expect(page.getByRole("heading", { name })).toBeVisible();
  await expectAccessible(page);

  // The visitor reads out a code to prove that the address is theirs.
  await page.getByRole("button", { name: "Verify email address" }).click();
  await page.getByRole("button", { name: "Send code" }).click();
  await expect(page.getByLabel("Code")).toBeVisible();
  const code = /\b\d{6}\b/.exec(await newestMessage(request, email, started))![0];
  await page.getByLabel("Code").fill(code);
  await page.getByRole("dialog").getByRole("button", { name: "Verify" }).click();
  await expect(page.getByText(/^Verified on/)).toBeVisible();

  // The browser shows a test picture instead of a camera.
  // The button is pressed the moment it appears, so it must not appear before the picture.
  await page.evaluate(() => {
    new MutationObserver((_, observer) => {
      const buttons = [...document.querySelectorAll("button")];
      const take = buttons.find((button) => button.textContent === "Take photo");
      if (!take) return;
      observer.disconnect();
      take.click();
    }).observe(document.body, { childList: true, subtree: true });
  });
  await page.getByRole("button", { name: "Add photo" }).click();
  await expect(page.getByRole("img", { name: "The new photo" })).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: "Use this photo" }).click();
  await expect(page.getByRole("button", { name: "Replace photo" })).toBeVisible();
  const portrait = page.locator("main img").first();
  await expect.poll(() => portrait.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(720);

  // Files that are not what they seem never reach anybody.
  await page.getByRole("button", { name: "Add document" }).click();
  await expectAccessible(page);
  await page.getByRole("button", { name: "Upload" }).click();
  await expect(page.getByText("Choose a type of document.")).toBeVisible();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Type of document").selectOption("Company ID");
  await dialog
    .getByLabel("File")
    .setInputFiles({ ...pdf("id.pdf"), buffer: Buffer.from("<html></html>") });
  await dialog.getByRole("button", { name: "Upload" }).click();
  await expect(dialog.getByRole("alert")).toContainText("not a complete PDF");
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Add document" }).click();
  await upload(page, pdf("infected.pdf", testVirus), "PAN card");
  await expect(page.getByText("the file contains malware")).toBeVisible({ timeout: 20_000 });

  // A document is rejected, uploaded again and verified.
  await page.getByRole("button", { name: "Add document" }).click();
  await upload(page, pdf("passport.pdf"), "Passport");
  await expect(page.getByText("Waiting for review")).toBeVisible({ timeout: 20_000 });
  const passport = page.getByRole("listitem").filter({ hasText: "Passport" });
  await passport.getByRole("button", { name: "Review Passport" }).click();
  await expect(dialog.getByRole("link", { name: /Open the PDF/ })).toBeVisible();
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Reject" }).click();
  await dialog.getByLabel("Why do you reject it?").fill("The name can't be read");
  await dialog.getByRole("button", { name: "Reject document" }).click();
  await expect(passport.getByText(/Rejected by Ravi Iyer .*The name can't be read/)).toBeVisible();
  await passport.getByRole("button", { name: "Upload again" }).click();
  await upload(page, pdf("passport-2.pdf", "clearer"));
  await expect(passport.getByText("Waiting for review")).toBeVisible({ timeout: 20_000 });
  await expect(passport.getByText("Earlier versions (1)")).toBeVisible();
  await expectAccessible(page);

  await page.getByRole("link", { name: "Documents to review" }).click();
  await page.getByRole("button", { name: `Review Passport of ${name}` }).click();
  const link = dialog.getByRole("link", { name: /Open the PDF/ });
  const file = await request.get((await link.getAttribute("href"))!);
  expect(file.headers()).toMatchObject({
    "content-type": "application/pdf",
    "cache-control": "private, no-store",
  });
  await dialog.getByRole("button", { name: "Verify" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("button", { name: `Review Passport of ${name}` })).toBeHidden();
  await expectAccessible(page);

  // Next time, reception finds them instead of registering them twice.
  await page.getByRole("link", { name: "Visitors" }).click();
  await page.getByRole("link", { name: "Register visitor" }).click();
  await page.getByLabel("Full name").fill("Kabir");
  await page.getByLabel("Email").fill(email);
  await page.getByRole("link", { name }).click();
  await expect(page.getByText(/^Verified by Ravi Iyer/)).toBeVisible();
  await page.getByRole("link", { name: "All visitors" }).click();
  await page.getByLabel(/^Name, organization/).fill(email);
  await expect(page.getByRole("link", { name })).toBeVisible();
  await expect(page.getByText("k•••@example.com")).toHaveCount(1);
  await expectAccessible(page);
  checkConsole();
});
