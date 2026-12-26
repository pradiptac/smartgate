import { expect, test } from "@playwright/test";

import {
  admin,
  dayAhead,
  expectAccessible,
  newestMessage,
  pdf,
  signIn,
  visitor,
  visitorBehindADoor,
  watchConsole,
} from "./support";

test("a visitor books, moves and follows a visit", async ({ page, request, browser }) => {
  test.setTimeout(120_000);
  const checkConsole = watchConsole(page);
  const started = new Date();
  const number = `98${String(started.getTime()).slice(-8)}`;
  const name = `Tara Bose ${started.getTime()}`;
  await page.goto(`${visitor}/demo`);
  await expect(page).toHaveTitle("Visit Demo Works");
  await expectAccessible(page);

  // The contact can be verified with the keyboard alone.
  await page.keyboard.press("Tab");
  await expect(page.getByRole("radio", { name: "Text message" })).toBeFocused();
  await page.keyboard.press("Tab");
  await page.keyboard.type(number);
  await page.keyboard.press("Enter");
  await expect(page.getByLabel("Code")).toBeFocused();
  await expectAccessible(page);
  const text = await newestMessage(request, `91${number}@sms.localhost`, started);
  await page.keyboard.type(/\b\d{6}\b/.exec(text)![0]);
  await page.keyboard.press("Enter");

  await expect(page.getByRole("heading", { name: "Whom do you want to meet?" })).toBeVisible();
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByText("Choose the person from the list.")).toBeVisible();
  await expect(page.getByText("Say what the visit is about.")).toBeVisible();
  await page.getByLabel("Person to meet").fill("Asha");
  await page.getByRole("button", { name: "Asha Menon" }).click();
  await page.getByLabel("Day").fill(dayAhead(3));
  await page.getByLabel("From").fill("10:00");
  await page.getByLabel("Until").fill("09:00");
  await page.getByLabel("Purpose").fill("Talk about the new boilers");
  await expectAccessible(page);
  await page.getByRole("button", { name: "Continue" }).click();

  // What the server finds wrong with the time leads back to the time.
  await expect(page.getByRole("heading", { name: "Who is coming?" })).toBeVisible();
  await page.getByLabel("Your full name").fill(name);
  await page.getByRole("button", { name: "Add someone who comes along" }).click();
  await page.getByLabel("Person 2").fill("Dev Bose");
  await page.getByRole("button", { name: "Request visit" }).click();
  await expect(page.getByText("Choose a type of document.")).toBeVisible();
  await expectAccessible(page);
  await page.getByLabel("Type of document").selectOption("Driving licence");
  await page.getByLabel("File").setInputFiles(pdf("licence.pdf"));
  await page.getByRole("button", { name: "Request visit" }).click();
  await expect(page.getByText(/Choose a time after the start of the visit/)).toBeVisible();
  await page.getByRole("button", { name: "Change the visit" }).click();
  await page.getByLabel("Until").fill("11:00");
  await page.getByRole("button", { name: "Continue" }).click();

  // Nothing has to be entered twice.
  await expect(page.getByLabel("Your full name")).toHaveValue(name);
  await expect(page.getByLabel("Person 2")).toHaveValue("Dev Bose");
  await page.getByRole("button", { name: "Request visit" }).click();
  await expect(page.getByRole("heading", { name: "Request sent" })).toBeVisible();
  await expect(page.getByText("Reception will check it.")).toBeVisible({ timeout: 20_000 });
  await expectAccessible(page);

  // The person to meet approves, and the visitor gets a link with the answer.
  const office = await browser.newContext({ viewport: { width: 1366, height: 768 } });
  const host = await office.newPage();
  await host.goto(`${admin}/hosting`);
  await signIn(host, "demo", "asha@demo.example", "gatepass-demo-1");
  const asked = host
    .getByRole("region", { name: "Waiting for your answer" })
    .getByRole("listitem")
    .filter({ hasText: name });
  await expect(asked.getByText("Talk about the new boilers")).toBeVisible();
  await expectAccessible(host);
  const approved = new Date();
  await asked.getByRole("button", { name: "Approve" }).click();
  await host.getByLabel("Message to the visitor (optional)").fill("Ask for me at gate 2");
  await expectAccessible(host);
  await host.getByRole("button", { name: "Approve visit" }).click();
  await expect(host.getByRole("dialog")).toBeHidden();
  await expect(asked).toBeHidden();
  await expect(host.getByRole("button", { name })).toBeVisible();
  const answer = await newestMessage(request, `91${number}@sms.localhost`, approved);
  await page.goto("about:blank");
  await page.goto(/http\S+\/booking#\S+/.exec(answer)![0]);
  await expect(page.getByRole("heading", { name: "Your visit is approved" })).toBeVisible();
  await expect(page.getByText("Ask for me at gate 2")).toBeVisible();
  await expectAccessible(page);

  // Another time needs another answer.
  await page.getByRole("button", { name: "Change time" }).click();
  await page.getByLabel("From").fill("14:00");
  await page.getByLabel("Until").fill("15:00");
  await page.getByLabel("Reason (optional)").fill("My train is late");
  await expectAccessible(page);
  await page.getByRole("button", { name: "Move visit" }).click();
  await expect(page.getByRole("heading", { name: "Request sent" })).toBeVisible();
  await host.reload();
  await expect(
    asked.getByText(/The visitor asks to move it from .*My train is late/),
  ).toBeVisible();
  await asked.getByRole("button", { name: "Decline" }).click();
  await host.getByLabel("Reason").fill("I am away in the afternoon");
  await host.getByRole("button", { name: "Decline visit" }).click();
  await expect(asked).toBeHidden();
  await page.reload();
  await expect(page.getByRole("heading", { name: "Your visit was declined" })).toBeVisible();
  await expect(page.getByText("I am away in the afternoon")).toBeVisible();
  await expect(page.getByRole("button", { name: "Change time" })).toBeHidden();
  await expectAccessible(page);
  await office.close();
  checkConsole();
});

test("a visitor cancels, and a wrong link says what to do", async ({ page, request }) => {
  const started = new Date();
  const email = `cancel-${started.getTime()}@example.com`;
  await page.goto(`${admin}/hosting/new`);
  await signIn(page, "demo", "asha@demo.example", "gatepass-demo-1");
  await page.getByLabel("Visitor’s full name").fill("Ira Paul");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Day").fill(dayAhead(5));
  await page.getByLabel("From").fill("09:00");
  await page.getByLabel("Until").fill("09:30");
  await page.getByLabel("Purpose").fill("Interview");
  await page.getByRole("button", { name: "Send invitation" }).click();
  await expect(page).toHaveURL(`${admin}/hosting`);
  const link = /http\S+\/booking#\S+/.exec(await newestMessage(request, email, started))![0];
  await page.goto(link);
  // A window opens and closes from the keyboard, and gives the focus back.
  const cancel = page.getByRole("button", { name: "Cancel visit" });
  await cancel.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByLabel("Reason (optional)")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(cancel).toBeFocused();
  await cancel.click();
  await expectAccessible(page);
  await page.getByRole("dialog").getByRole("button", { name: "Cancel visit" }).click();
  await expect(page.getByRole("heading", { name: "This visit is cancelled" })).toBeVisible();

  await page.goto(link.slice(0, -5));
  await expect(page.getByRole("heading", { name: "This link does not work" })).toBeVisible();
  await expectAccessible(page);
});

test("an unknown organization gets a page that says so", async ({ page }) => {
  const response = await page.goto(`${visitor}/nowhere`);
  expect(response!.status()).toBe(404);
  await expect(page.getByRole("heading", { name: "No visitor page here" })).toBeVisible();
});

test("without a connection the app says so, and it keeps nothing about a visit", async ({
  page,
}) => {
  // Switching the browser offline would leave the service worker of Firefox connected.
  const door = await visitorBehindADoor();
  const visitor = door.url;
  await page.goto(`${visitor}/demo`);
  const manifest = await page.locator("link[rel=manifest]").getAttribute("href");
  const app = (await (await page.request.get(visitor + manifest)).json()) as object;
  expect(app).toMatchObject({ start_url: "/demo", name: "Visit Demo Works" });
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  await page.goto(`${visitor}/demo/booking#not-a-real-key`);
  await expect(page.getByRole("heading", { name: "This link does not work" })).toBeVisible();
  await page.goto(`${visitor}/p#not-a-real-key`);
  await expect(page.getByRole("heading", { name: "This pass does not exist" })).toBeVisible();

  const kept = await page.evaluate(async () => {
    const urls: string[] = [];
    for (const name of await caches.keys()) {
      for (const request of await (await caches.open(name)).keys()) urls.push(request.url);
    }
    return {
      urls: urls.sort(),
      stored: localStorage.length + sessionStorage.length,
      cookies: document.cookie,
    };
  });
  expect(kept).toEqual({
    urls: [`${visitor}/offline.css`, `${visitor}/offline.html`],
    stored: 0,
    cookies: "",
  });

  door.shut();
  await page.reload();
  await expect(page.getByRole("heading", { name: "You have no connection" })).toBeVisible();
  await expectAccessible(page);
  door.reopen();
  await page.reload();
  await expect(page.getByRole("heading", { name: "This pass does not exist" })).toBeVisible();
  door.close();
});
