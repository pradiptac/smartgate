import { execFileSync } from "node:child_process";
import { createHmac } from "node:crypto";
import { writeFileSync } from "node:fs";
import { connect, createServer, type AddressInfo, type Socket } from "node:net";

import AxeBuilder from "@axe-core/playwright";
import {
  chromium,
  expect,
  type APIRequestContext,
  type Browser,
  type BrowserContext,
  type Download,
  type Locator,
  type Page,
  type TestInfo,
} from "@playwright/test";
import jsQR from "jsqr";

export const admin = "http://localhost:3000";
export const reception = "http://localhost:3001";
export const visitor = "http://localhost:3002";
/** The employee app, built for a browser. */
export const employeeApp = "http://localhost:3003";
/** The security app, built for a browser. */
export const securityApp = "http://localhost:3004";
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
  // The title of a page follows a moment after the page itself.
  await expect(page).toHaveTitle(/./);
  // These rules are about web pages. Mobile apps have no landmarks, and the phone itself
  // scrolls their lists, so a list needs no keyboard focus. In a screen reader for Android it
  // would add a stop that does nothing.
  const rules = [employeeApp, securityApp].some((app) => page.url().startsWith(app))
    ? ["region", "scrollable-region-focusable"]
    : [];
  const { violations } = await new AxeBuilder({ page }).disableRules(rules).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join(", ")}`)).toEqual([]);
}

/** Finds words that were left in English, apart from names. */
export async function expectHindi(page: Page, names: string[] = []) {
  const text = await page.locator("body").evaluate((body: HTMLElement) => body.innerText);
  const known = ["English", "GatePass", "PDF", "JPEG", "PNG", "MB", "SMS", "am", "pm"];
  const rest = names.reduce((left, name) => left.replaceAll(name, ""), text);
  const words = rest.match(/[A-Za-z]{2,}/g) ?? [];
  expect(words.filter((word) => !known.includes(word))).toEqual([]);
}

/** How many screenshots a test took. In Safari, each one adds an empty style, which is blocked. */
const screenshots = new WeakMap<Page, number>();

/** Fails the test if the browser reports an error, such as a blocked script. */
export function watchConsole(page: Page, allowed = /status of (401|422)/) {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  page.on("console", (message) => {
    if (message.type() === "error" && !allowed.test(message.text())) {
      errors.push(`${message.text()} ${message.location().url}`);
    }
  });
  return () => {
    const isWebkit = page.context().browser()?.browserType().name() === "webkit";
    let ours = isWebkit ? (screenshots.get(page) ?? 0) : 0;
    const theirs = errors.filter((e) => !e.startsWith("Refused to apply a style") || ours-- <= 0);
    expect(theirs).toEqual([]);
  };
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
export async function joinAsAdministrator(
  page: Page,
  request: APIRequestContext,
  options: { plan?: string } = {},
) {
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
    ...(options.plan ? ["--plan", options.plan] : ["--mode", "dedicated"]),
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
  operate("tenant", ...flags);
}

/** Runs the command that operators use for customers and their subscriptions. */
export function operate(...words: string[]) {
  const command = 'set -a; . ./.env; cd backend && go run ./cmd/provision "$@"';
  execFileSync("sh", ["-c", command, "sh", ...words]);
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
  const page = what.page();
  screenshots.set(page, (screenshots.get(page) ?? 0) + 1);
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

/** What is in a file that the browser saved. */
export async function contents(file: Download) {
  const parts: Buffer[] = [];
  for await (const part of await file.createReadStream()) parts.push(part as Buffer);
  return Buffer.concat(parts);
}

/** What a scanner reads from a code on the screen. */
export async function scan(code: Locator) {
  const { data, width, height } = await pixels(code);
  return jsQR(data, width, height)?.data;
}

export const demo = "gatepass-demo-1";
export const wide = { viewport: { width: 1366, height: 768 } };

/** Clocks at the demo location, some minutes from now but still today. */
export function soon(minutes: number) {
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
export async function arrive(desk: Page, boss: Page, request: APIRequestContext, name: string) {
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

/** The visitor app at an address of its own, which can lose its connection. */
export async function visitorBehindADoor() {
  const sockets = new Set<Socket>();
  let open = true;
  const door = createServer((caller) => {
    if (!open) return caller.destroy();
    const app = connect(Number(new URL(visitor).port), "localhost");
    for (const [one, other] of [
      [caller, app],
      [app, caller],
    ] as const) {
      sockets.add(one);
      one.on("error", () => other.destroy());
      one.on("close", () => sockets.delete(one));
      one.pipe(other);
    }
  });
  await new Promise<void>((resolve) => door.listen(0, "localhost", resolve));
  const shut = () => {
    open = false;
    sockets.forEach((socket) => socket.destroy());
  };
  return {
    url: `http://localhost:${(door.address() as AddressInfo).port}`,
    shut,
    reopen: () => void (open = true),
    close: () => {
      shut();
      door.close();
    },
  };
}

const isChromium = (browser: Browser | null) => browser?.browserType().name() === "chromium";

/** Safari and Firefox have no test picture of their own, so this draws one: a code, or grey. */
export async function giveCamera(
  context: BrowserContext,
  code?: Awaited<ReturnType<typeof pixels>>,
) {
  if (isChromium(context.browser())) return;
  const seen = code && { ...code, data: Array.from(code.data) };
  await context.addInitScript((seen) => {
    const getUserMedia = () => {
      const canvas = document.createElement("canvas");
      canvas.width = 1280;
      canvas.height = 720;
      const paint = canvas.getContext("2d")!;
      const code = document.createElement("canvas");
      if (seen) {
        [code.width, code.height] = [seen.width, seen.height];
        const picture = new ImageData(Uint8ClampedArray.from(seen.data), seen.width, seen.height);
        code.getContext("2d")!.putImageData(picture, 0, 0);
      }
      let shade = 200;
      setInterval(() => {
        // A camera sends new pictures only when something moves.
        paint.fillStyle = `rgb(200 200 ${(shade = shade === 200 ? 204 : 200)})`;
        paint.fillRect(0, 0, 1280, 720);
        // As small as on a phone at arm's length.
        if (seen) paint.drawImage(code, 540, 260, 200, 200);
      }, 100);
      return Promise.resolve(canvas.captureStream(10));
    };
    Object.defineProperty(navigator, "mediaDevices", { value: { getUserMedia } });
  }, seen);
}

/** A browser whose camera sees the code on a pass. */
export async function browserThatSees(
  browser: Browser,
  link: string,
  info: TestInfo,
): Promise<Pick<Browser, "newContext" | "close">> {
  const phone = await browser.newPage({ viewport: { width: 400, height: 900 } });
  await phone.goto(link);
  const code = phone.getByRole("img", { name: "The code to show at the gate" });
  const seen = await pixels(code);
  await phone.close();
  if (!isChromium(browser)) {
    const newContext: Browser["newContext"] = async (options) => {
      const context = await browser.newContext(options);
      await giveCamera(context, seen);
      return context;
    };
    return { newContext, close: () => Promise.resolve() };
  }
  const { data, width, height } = seen;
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

/** Goes to a page through the tab along the top that it belongs to. */
export async function openPage(page: Page, tab: string, name: string) {
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: tab, exact: true })
    .click();
  await page
    .getByRole("navigation", { name: tab, exact: true })
    .getByRole("link", { name })
    .click();
}
