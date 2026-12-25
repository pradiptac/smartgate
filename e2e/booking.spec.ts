import { expect, test } from "@playwright/test";

import {
  admin,
  dayAhead,
  expectAccessible,
  joinAsAdministrator,
  newestMessage,
  pdf,
  reception,
  signIn,
  visitor,
  watchConsole,
} from "./support";

test("an invited visitor sends a document and reception prepares the visit", async ({
  page,
  request,
  browser,
}) => {
  test.setTimeout(120_000);
  const checkConsole = watchConsole(page);
  const started = new Date();
  const mark = started.getTime();
  const name = `Leela Das ${mark}`;
  const email = `leela-${mark}@example.com`;
  const day = dayAhead(2);
  await page.goto(`${admin}/visits`);
  await signIn(page, "demo", "asha@demo.example", "gatepass-demo-1");
  await page.getByRole("link", { name: "Invite a visitor" }).click();
  await page.getByRole("button", { name: "Send invitation" }).click();
  await expect(page.getByText("Enter the visitor's name.")).toBeVisible();
  await page.getByLabel("Visitor’s full name").fill(name);
  await page.getByLabel("Day").fill(day);
  await page.getByLabel("From").fill("09:30");
  await page.getByLabel("Until").fill("10:15");
  await page.getByLabel("Purpose").fill("Sample inspection");
  await page.getByRole("button", { name: "Send invitation" }).click();
  await expect(page.getByLabel("Mobile number")).toHaveAttribute("aria-invalid", "true");
  await expectAccessible(page);
  await page.getByLabel("Email").fill(email);
  await page.getByRole("button", { name: "Send invitation" }).click();
  await expect(page).toHaveURL(`${admin}/visits`);
  await expect(page.getByRole("button", { name })).toBeVisible();

  const elsewhere = await browser.newContext();
  const guest = await elsewhere.newPage();
  const invitation = await newestMessage(request, email, started);
  await guest.goto(/http\S+\/booking#\S+/.exec(invitation)![0]);
  await expect(guest.getByRole("heading", { name: "Your visit is approved" })).toBeVisible();
  await expectAccessible(guest);
  await guest.getByRole("button", { name: "Send document" }).click();
  await guest.getByLabel("Type of document").selectOption("Passport");
  await guest.getByLabel("File").setInputFiles(pdf("passport.pdf"));
  await expectAccessible(guest);
  await guest.getByRole("button", { name: "Upload" }).click();
  await expect(guest.getByText("Reception will check it.")).toBeVisible({ timeout: 20_000 });

  // Reception finds the visit on its day and checks the document before anybody arrives.
  const front = await browser.newContext({ viewport: { width: 1366, height: 768 } });
  const desk = await front.newPage();
  await desk.goto(`${reception}/visits`);
  await signIn(desk, "demo", "reception@demo.example", "gatepass-demo-1");
  await desk.getByLabel("Day").fill(day);
  await desk.getByLabel("Name, mobile number, email or pass number").fill(name);
  await expect(desk.getByRole("main").getByRole("listitem")).toHaveCount(1);
  await expect(desk.getByText("Identity not checked yet")).toBeVisible();
  await expectAccessible(desk);
  await desk.getByRole("link", { name }).click();
  await expect(desk.getByText("Invited by the person to meet")).toBeVisible();
  await expectAccessible(desk);
  await desk.getByRole("link", { name }).click();
  await desk.getByRole("button", { name: "Review Passport" }).click();
  await desk.getByRole("button", { name: "Verify", exact: true }).click();
  await expect(desk.getByText(/^Verified by Ravi Iyer/)).toBeVisible();
  await desk.getByRole("link", { name: /09:30/ }).click();
  await expect(desk.getByText("Identity verified")).toBeVisible();
  await guest.reload();
  await expect(guest.getByText("Reception has checked your document.")).toBeVisible();

  // The host calls it off, and the visitor reads why.
  await page.getByRole("button", { name }).click();
  await expectAccessible(page);
  await page.getByRole("button", { name: "Cancel visit" }).click();
  await page.getByLabel("Reason").fill("The samples are late");
  await page.getByRole("button", { name: "Cancel visit" }).click();
  await expect(page.getByRole("button", { name })).toBeHidden();
  await guest.reload();
  await expect(guest.getByRole("heading", { name: "This visit is cancelled" })).toBeVisible();
  await expect(guest.getByText("The samples are late")).toBeVisible();
  await elsewhere.close();
  await front.close();
  checkConsole();
});

test("reception books somebody at the desk and moves the visit", async ({ page, browser }) => {
  test.setTimeout(90_000);
  const checkConsole = watchConsole(page);
  const mark = Date.now();
  const name = `Omar Khan ${mark}`;
  await page.goto(`${reception}/visitors/new`);
  await signIn(page, "demo", "reception@demo.example", "gatepass-demo-1");
  await page.getByLabel("Full name").fill(name);
  await page.getByLabel("Email").fill(`omar-${mark}@example.com`);
  await page.getByRole("button", { name: "Register visitor" }).click();
  await page.getByRole("link", { name: "Start a visit" }).click();
  await expect(page.getByRole("heading", { name: `A visit of ${name}` })).toBeVisible();
  await page.getByRole("button", { name: "Ask for approval" }).click();
  await expect(page.getByText("Choose the person from the list.")).toBeVisible();
  await expect(page.getByText("Choose when the visit ends.")).toBeVisible();
  await expectAccessible(page);
  // Whatever the time is now, tomorrow at ten is ahead.
  await page.getByRole("radio", { name: "At another time" }).check();
  await page.getByLabel("Person to meet").fill("asha");
  await page.getByRole("button", { name: "Asha Menon" }).click();
  await page.getByLabel("Day").fill(dayAhead(4));
  await page.getByLabel("From").fill("10:00");
  await page.getByLabel("Until").fill("11:00");
  await page.getByLabel("Purpose").fill("Lift maintenance");
  await page.getByRole("button", { name: "Add someone who comes along" }).click();
  await page.getByLabel("Person 2").fill("Lina Roy");
  await expectAccessible(page);
  await page.getByRole("button", { name: "Ask for approval" }).click();
  await expect(page.getByText("Waiting for an answer")).toBeVisible();
  await expect(page.getByRole("link", { name: "Lina Roy" })).toBeVisible();
  // Reception can't answer for the person to meet.
  await expect(page.getByRole("button", { name: /Approve/ })).toBeHidden();

  const office = await browser.newContext({ viewport: { width: 1366, height: 768 } });
  const boss = await office.newPage();
  await boss.goto(`${admin}/visits`);
  await signIn(boss, "demo", "asha@demo.example", "gatepass-demo-1");
  const asked = boss
    .getByRole("region", { name: "Waiting for your answer" })
    .getByRole("listitem")
    .filter({ hasText: name });
  await asked.getByRole("button", { name: "Approve" }).click();
  await boss.getByRole("button", { name: "Approve visit" }).click();
  await expect(asked).toBeHidden();
  await office.close();

  await page.reload();
  await expect(page.getByText("Approved by Asha Menon")).toBeVisible();
  await page.getByRole("button", { name: "Change time" }).click();
  await page.getByLabel("From").fill("12:00");
  await page.getByLabel("Until").fill("13:00");
  await expectAccessible(page);
  await page.getByRole("button", { name: "Move visit" }).click();
  await expect(page.getByText(/Reception asks to move it from .*10:00/)).toBeVisible();
  await page.getByRole("button", { name: "Cancel visit" }).click();
  await page.getByLabel("Reason").fill("They called to say no");
  await page.getByRole("dialog").getByRole("button", { name: "Cancel visit" }).click();
  await expect(page.getByText("Cancelled by Ravi Iyer")).toBeVisible();
  await expect(page.getByRole("button", { name: "Change time" })).toBeHidden();
  await expectAccessible(page);
  checkConsole();
});

test("an administrator sets the booking rules", async ({ page, request }) => {
  test.setTimeout(90_000);
  const slug = await joinAsAdministrator(page, request);
  await page.goto(`${admin}/organization`);
  await page.getByLabel("Hours to answer a request").fill("0");
  await page.getByRole("button", { name: "Save booking rules" }).click();
  await expect(page.getByText("Enter a number of hours from 1 to 720.")).toBeVisible();
  await page.getByLabel("Hours to answer a request").fill("8");
  await page.getByLabel("Privacy notice").fill("We keep your details for one year.");
  await page.getByRole("button", { name: "Save booking rules" }).click();
  await expect(page.getByText("Booking rules saved.")).toBeVisible();
  await expectAccessible(page);
  await page.goto(`${visitor}/${slug}`);
  await expect(page.getByRole("heading", { name: "How can we reach you?" })).toBeVisible();

  await page.goto(`${admin}/organization`);
  await page.getByLabel("Visitors can book online").uncheck();
  await page.getByRole("button", { name: "Save booking rules" }).click();
  await expect(page.getByText("Booking rules saved.")).toBeVisible();
  await page.goto(`${visitor}/${slug}`);
  await expect(page.getByRole("heading", { name: "Visits are by invitation" })).toBeVisible();
  await expectAccessible(page);
});

test("an administrator answers for somebody without an account", async ({ page, request }) => {
  test.setTimeout(90_000);
  await joinAsAdministrator(page, request);
  await page.goto(`${admin}/employees/new`);
  await page.getByLabel("Full name").fill("Nikhil Shah");
  await page.getByLabel("Send an invitation to join").uncheck();
  await page.getByRole("button", { name: "Add employee" }).click();
  await expect(page.getByRole("heading", { name: "Nikhil Shah" })).toBeVisible();

  await page.goto(`${reception}/visitors/new`);
  await page.getByLabel("Full name").fill("Farah Ali");
  await page.getByLabel("Email").fill("farah@example.com");
  await page.getByRole("button", { name: "Register visitor" }).click();
  await page.getByRole("link", { name: "Start a visit" }).click();
  await page.getByLabel("Person to meet").fill("nikhil");
  await page.getByRole("button", { name: "Nikhil Shah" }).click();
  await page.getByLabel("Until about").fill("23:59");
  await page.getByLabel("Purpose").fill("Pest control");
  await page.getByRole("button", { name: "Ask for approval" }).click();
  await expect(page.getByText(/Nikhil Shah can't answer at the moment/)).toBeVisible();
  await expectAccessible(page);

  await page.goto(`${admin}/visits`);
  const asked = page
    .getByRole("region", { name: "Nobody else can answer these" })
    .getByRole("listitem");
  await expect(asked.getByText("Pest control")).toBeVisible();
  await expectAccessible(page);
  await asked.getByRole("button", { name: "Approve" }).click();
  await page.getByLabel("Why do you answer for Nikhil Shah?").fill("I called, the visit is fine");
  await page.getByRole("button", { name: "Approve visit" }).click();
  await expect(asked).toBeHidden();
});
