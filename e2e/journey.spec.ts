import { expect, test } from "@playwright/test";

import {
  admin,
  demo,
  newestMessage,
  pdf,
  reception,
  scan,
  signIn,
  soon,
  visitor,
  watchConsole,
  wide,
} from "./support";

// The whole way of a visitor (blueprint 25), through every app that takes part.
test("a visitor books online, is approved and checked, comes in, leaves, and is in the report", async ({
  page: phone,
  request,
  browser,
}) => {
  test.setTimeout(180_000);
  const open = async (who: string, path: string) => {
    const page = await (await browser.newContext(wide)).newPage();
    await page.goto(path);
    await signIn(page, "demo", `${who}@demo.example`, demo);
    await expect(page.getByRole("button", { name: "Sign out" }).first()).toBeVisible();
    return page;
  };
  const checkConsole = watchConsole(phone);
  const started = new Date();
  const today = started.toLocaleDateString("en-CA", { timeZone: "Asia/Kolkata" });
  const name = `Nila Sen ${started.getTime()}`;
  const email = `nila-${started.getTime()}@example.com`;

  // Booking, contact verification and the identity document.
  await phone.goto(`${visitor}/demo`);
  await phone.getByText("Email", { exact: true }).click();
  await phone.getByLabel("Email address").fill(email);
  await phone.getByRole("button", { name: "Send code" }).click();
  const text = await newestMessage(request, email, started);
  await phone.getByLabel("Code").fill(/\b\d{6}\b/.exec(text)![0]);
  await phone.getByRole("button", { name: "Verify" }).click();
  await phone.getByLabel("Person to meet").fill("Asha");
  await phone.getByRole("button", { name: "Asha Menon" }).click();
  await phone.getByLabel("Day").fill(today);
  await phone.getByLabel("From").fill(soon(3));
  await phone.getByLabel("Until").fill(soon(60));
  await phone.getByLabel("Purpose").fill("Safety audit");
  await phone.getByRole("button", { name: "Continue" }).click();
  await phone.getByLabel("Your full name").fill(name);
  await phone.getByLabel("Type of document").selectOption("Passport");
  await phone.getByLabel("File").setInputFiles(pdf("passport.pdf"));
  await phone.getByRole("button", { name: "Request visit" }).click();
  await expect(phone.getByRole("heading", { name: "Request sent" })).toBeVisible();
  await expect(phone.getByText("Reception will check it.")).toBeVisible({ timeout: 20_000 });

  // The person to meet approves. The pass comes with it.
  const host = await open("asha", `${admin}/hosting`);
  const asked = host
    .getByRole("region", { name: "Waiting for your answer" })
    .getByRole("listitem")
    .filter({ hasText: name });
  await asked.getByRole("button", { name: "Approve" }).click();
  await host.getByRole("button", { name: "Approve visit" }).click();
  await expect(asked).toBeHidden();
  await phone.reload();
  await expect(phone.getByRole("heading", { name: "Your visit is approved" })).toBeVisible();
  await phone.getByRole("link", { name: "Open your pass" }).click();
  await expect(phone.getByRole("status")).toContainText("Go to reception first");
  const code = await scan(phone.getByRole("img", { name: "The code to show at the gate" }));
  expect(code).toBeTruthy();

  // That pass opens no gate before reception has checked the document.
  const guard = await open("security", `${reception}/gate`);
  const device = `Journey ${started.getTime()}`;
  await guard.getByLabel("Name of this device").fill(device);
  await guard.getByRole("button", { name: "Ask for approval" }).click();
  const lead = await open("supervisor", `${reception}/gate/devices`);
  const row = lead.getByRole("listitem").filter({ hasText: device });
  await row.getByRole("button", { name: "Approve" }).click();
  await lead.getByRole("button", { name: "Approve device" }).click();
  await expect(row.getByText("Approved")).toBeVisible();
  const reader = guard.getByLabel("Code reader");
  const result = guard.getByRole("region", { name: "Result of the scan" });
  const show = async () => {
    await reader.fill(code!);
    await reader.press("Enter");
  };
  await expect(reader).toBeFocused({ timeout: 15_000 });
  await show();
  await expect(result.getByRole("heading", { name: "Identity not checked" })).toBeVisible();
  await expect(result.getByRole("button", { name: "Let in", exact: true })).toBeHidden();

  // Reception verifies it.
  const desk = await open("reception", `${reception}/visits`);
  await desk.getByLabel("Name, mobile number, email or pass number").fill(name);
  await desk.getByRole("main").getByRole("link", { name }).click();
  await expect(desk.getByText("Safety audit")).toBeVisible();
  const visit = desk.url();
  await desk.getByRole("link", { name, exact: true }).click();
  await desk.getByRole("button", { name: "Review Passport" }).click();
  await desk.getByRole("button", { name: "Verify", exact: true }).click();
  await expect(desk.getByText(/^Verified by Ravi Iyer/)).toBeVisible();

  // Security lets the visitor in and later out.
  await show();
  await expect(result.getByRole("heading", { name: "Pass is valid" })).toBeVisible();
  await result.getByRole("button", { name: "Let in", exact: true }).click();
  await expect(result.getByRole("heading", { name: `${name} is in` })).toBeVisible();
  await desk.goto(`${reception}/emergency`);
  await expect(desk.getByRole("row").filter({ hasText: name })).toContainText("Asha Menon");

  await guard.getByRole("radio", { name: "Going out" }).check({ force: true });
  await show();
  await result.getByRole("button", { name: "Let out" }).click();
  await expect(result.getByRole("heading", { name: `${name} has left` })).toBeVisible();

  // The same code opens nothing any more, and every record tells the same story.
  await guard.getByRole("radio", { name: "Coming in" }).check({ force: true });
  await show();
  await expect(result.getByRole("heading", { name: "Already used" })).toBeVisible();
  await desk.goto(visit);
  await expect(desk.getByText("Completed").first()).toBeVisible();
  await expect(desk.getByText(/^Came in .*, left /)).toBeVisible();
  await desk.goto(`${reception}/reports`);
  await expect(desk.getByRole("row").filter({ hasText: name })).toContainText(
    /Main gate.*Main gate.*Left/,
  );
  await lead.goto(`${reception}/gate/activity`);
  await expect(lead.getByRole("listitem").filter({ hasText: name })).toHaveCount(4);
  await lead.goto(`${reception}/gate/devices`);
  await row.getByRole("button", { name: "Revoke" }).click();
  await lead.getByRole("button", { name: "Revoke device" }).click();
  await expect(row).toBeHidden();
  checkConsole();
});
