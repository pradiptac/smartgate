import { execFileSync } from "node:child_process";
import { createHmac } from "node:crypto";

import { expect, test, type Page } from "@playwright/test";

import { admin, expectAccessible, newestMessage, reception, watchConsole } from "./support";

async function signIn(page: Page, tenant: string, identifier: string, password: string) {
  await page.getByLabel("Organization ID").fill(tenant);
  await page.getByLabel("Email or mobile number").fill(identifier);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test("reception signs in, stays signed in after a reload, and signs out", async ({
  page,
  context,
}) => {
  const checkConsole = watchConsole(page);
  await page.goto(reception);
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await expectAccessible(page);

  await signIn(page, "demo", "reception@demo.example", "wrong password");
  await expect(page.getByRole("alert").first()).toBeFocused();
  await signIn(page, "demo", "reception@demo.example", "gatepass-demo-1");
  await expect(page.getByRole("heading", { name: "Ravi Iyer" })).toBeVisible();
  await expect(page.getByText("(this one)")).toBeVisible();
  await expectAccessible(page);

  const cookie = (await context.cookies()).find((c) => c.name === "gatepass_refresh");
  expect(cookie).toMatchObject({ httpOnly: true, sameSite: "Strict", path: "/api/v1/auth" });
  expect(await page.evaluate(() => document.cookie)).toBe("");

  await page.reload();
  await expect(page.getByRole("heading", { name: "Ravi Iyer" })).toBeVisible();
  await page.locator("header").getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  checkConsole();
});

test("an invited administrator sets a password and two-step verification", async ({
  page,
  request,
}) => {
  const checkConsole = watchConsole(page);
  const started = new Date();
  const slug = `e2e-${started.getTime()}`;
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

  const text = await newestMessage(request, email, started);
  await page.goto(/http\S+set-password\S+/.exec(text)![0]);
  await expect(page).toHaveURL(`${admin}/set-password`);
  await expectAccessible(page);
  const password = "correct horse battery staple";
  await page.getByLabel("New password").fill(password);
  await page.getByLabel("Repeat it").fill(password);
  await page.getByRole("button", { name: "Save password" }).click();
  await page.getByRole("link", { name: "Sign in" }).click();

  await signIn(page, slug, email, password);
  await page.getByRole("button", { name: "Show the QR code" }).click();
  await expect(page.getByRole("img", { name: /QR code/ })).toBeVisible();
  await expectAccessible(page);
  const secret = (await page.getByText(/^([A-Z2-7]{4} ?)+$/).innerText()).replaceAll(" ", "");
  await page.getByLabel("Code", { exact: true }).fill(oneTimeCode(secret));
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByRole("heading", { name: "Meera Rao" })).toBeVisible();
  checkConsole();
});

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
