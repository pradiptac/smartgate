import { execFileSync } from "node:child_process";
import { createHmac } from "node:crypto";

import AxeBuilder from "@axe-core/playwright";
import { expect, type APIRequestContext, type Locator, type Page } from "@playwright/test";
import jsQR from "jsqr";

export const admin = "http://localhost:3000";
export const reception = "http://localhost:3001";
export const visitor = "http://localhost:3002";
/** The employee app, built for a browser. */
export const employeeApp = "http://localhost:3003";
const mailbox = "http://localhost:8025/api/v1";

/** A complete PDF, as far as the checks go. */
export const pdf = (name: string, text = "") => ({
  name,
  mimeType: "application/pdf",
  buffer: Buffer.from(`%PDF-1.4\n${text}\n%%EOF\n`),
});

/** A day for a date field. */
export const dayAhead = (days: number) =>
  new Date(Date.now() + days * 86_400_000).toISOString().slice(0, 10);

/** The text of the newest message to somebody, once it arrives. */
export async function newestMessage(request: APIRequestContext, to: string, after: Date) {
  let text = "";
  await expect(async () => {
    const search = await request.get(`${mailbox}/search`, { params: { query: `to:"${to}"` } });
    const { messages } = (await search.json()) as { messages: { ID: string; Created: string }[] };
    const found = messages.find((m) => new Date(m.Created) >= after);
    expect(found, `a message to ${to}`).toBeTruthy();
    const message = await request.get(`${mailbox}/message/${found!.ID}`);
    text = ((await message.json()) as { Text: string }).Text;
  }).toPass({ timeout: 15_000 });
  return text;
}

export async function expectAccessible(page: Page) {
  // The mobile apps have no landmarks, which only web pages know.
  const rules = page.url().startsWith(employeeApp) ? ["region"] : [];
  const { violations } = await new AxeBuilder({ page }).disableRules(rules).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join(", ")}`)).toEqual([]);
}

/** Fails the test if the browser reports an error, such as a blocked script. */
export function watchConsole(page: Page, allowed = /status of (401|422)/) {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  page.on("console", (message) => {
    if (message.type() === "error" && !allowed.test(message.text())) {
      errors.push(`${message.text()} ${message.location().url}`);
    }
  });
  return () => expect(errors).toEqual([]);
}

export async function signIn(page: Page, tenant: string, identifier: string, password: string) {
  await page.getByLabel("Organization ID").fill(tenant);
  await page.getByLabel("Email or mobile number").fill(identifier);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

export const password = "correct horse battery staple";

/** Follows the newest invitation to somebody and leaves them at the sign-in page. */
export async function acceptInvitation(
  page: Page,
  request: APIRequestContext,
  email: string,
  after: Date,
) {
  const text = await newestMessage(request, email, after);
  await page.goto(/http\S+set-password\S+/.exec(text)![0]);
  await expect(page).toHaveURL(`${admin}/set-password`);
  await expectAccessible(page);
  await page.getByLabel("New password").fill(password);
  await page.getByLabel("Repeat it").fill(password);
  await page.getByRole("button", { name: "Save password" }).click();
  await page.getByRole("link", { name: "Sign in" }).click();
}

/** Sets up a new organization and signs in as its first administrator. Returns its ID. */
export async function joinAsAdministrator(page: Page, request: APIRequestContext) {
  const started = new Date();
  const slug = `e2e-${started.getTime()}-${Math.floor(Math.random() * 1000)}`;
  const email = `admin@${slug}.example`;
  provision(
    "--slug",
    slug,
    "--name",
    "Test Works",
    "--admin-name",
    "Meera Rao",
    "--admin-email",
    email,
  );
  await acceptInvitation(page, request, email, started);

  await signIn(page, slug, email, password);
  await page.getByRole("button", { name: "Show the QR code" }).click();
  await expect(page.getByRole("img", { name: /QR code/ })).toBeVisible();
  await expectAccessible(page);
  const secret = (await page.getByText(/^([A-Z2-7]{4} ?)+$/).innerText()).replaceAll(" ", "");
  await page.getByLabel("Code", { exact: true }).fill(oneTimeCode(secret));
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByRole("button", { name: "Sign out" }).first()).toBeVisible();
  return slug;
}

function provision(...flags: string[]) {
  const command = 'set -a; . ./.env; cd backend && go run ./cmd/provision tenant "$@"';
  execFileSync("sh", ["-c", command, "sh", ...flags]);
}

/** What an authenticator app would show now (RFC 6238). */
function oneTimeCode(secret: string) {
  let bits = "";
  for (const letter of secret) {
    bits += "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567".indexOf(letter).toString(2).padStart(5, "0");
  }
  const key = Buffer.from(bits.match(/.{8}/g)!.map((byte) => parseInt(byte, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigInt64BE(BigInt(Math.floor(Date.now() / 30_000)));
  const sum = createHmac("sha1", key).update(counter).digest();
  const value = sum.readUInt32BE(sum.at(-1)! & 0xf) & 0x7fffffff;
  return String(value % 1_000_000).padStart(6, "0");
}

/** The pixels of something on the screen, as large as a camera may see it. */
export async function pixels(what: Locator) {
  const picture = (await what.screenshot()).toString("base64");
  // The browser turns the picture into pixels.
  const { width, height, data } = await what.page().evaluate(async (data) => {
    const image = new Image();
    image.src = `data:image/png;base64,${data}`;
    await image.decode();
    // Small, which also keeps the transfer short.
    const width = 360;
    const height = Math.round((image.height / image.width) * width);
    const context = new OffscreenCanvas(width, height).getContext("2d")!;
    context.drawImage(image, 0, 0, width, height);
    return { width, height, data: Array.from(context.getImageData(0, 0, width, height).data) };
  }, picture);
  return { width, height, data: Uint8ClampedArray.from(data) };
}

/** What a scanner reads from a code on the screen. */
export async function scan(code: Locator) {
  const { data, width, height } = await pixels(code);
  return jsQR(data, width, height)?.data;
}
