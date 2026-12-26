import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

import {
  dayAhead,
  demo,
  employeeApp,
  expectAccessible,
  newestMessage,
  reception,
  signIn,
  watchConsole,
} from "./support";

const address = (name: string) => `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
const open = (page: Page) => signIn(page, "demo", "asha@demo.example", demo);
const tab = (page: Page, name: string) => page.getByRole("link", { name, exact: true }).click();

/** A visitor at the desk asks to see Asha Menon in some days. Returns the ID of the visit. */
async function ask(request: APIRequestContext, name: string, days: number) {
  const api = `${reception}/api/v1`;
  const call = async <T>(path: string, data: object, headers = {}) => {
    const answer = await request.post(`${api}${path}`, { data, headers });
    expect(answer.ok(), await answer.text()).toBeTruthy();
    return (await answer.json()) as T;
  };
  const { access_token } = await call<{ access_token: string }>("/auth/login", {
    tenant: "demo",
    identifier: "reception@demo.example",
    password: demo,
    client_type: "web",
  });
  const headers = { Authorization: `Bearer ${access_token}` };
  const get = async (path: string) =>
    (await (await request.get(`${api}${path}`, { headers })).json()) as {
      items: { id: string; name: string; full_name: string }[];
    };
  const { id: visitor_id } = await call<{ id: string }>(
    "/reception/visitors",
    { full_name: name, mobile: null, email: address(name) },
    headers,
  );
  const location = (await get("/admin/locations?search=main")).items[0]!;
  const host = (await get("/admin/employees?search=asha")).items[0]!;
  const { id } = await call<{ id: string }>(
    "/reception/walk-ins",
    {
      location_id: location.id,
      meeting_employee_id: host.id,
      visitor_id,
      purpose: "Pump maintenance",
      scheduled_start: `${dayAhead(days)}T05:00:00Z`,
      scheduled_end: `${dayAhead(days)}T06:00:00Z`,
    },
    { ...headers, "Idempotency-Key": crypto.randomUUID() },
  );
  return id;
}

test("an employee answers requests on their phone", async ({ page, request }) => {
  test.setTimeout(90_000);
  const checkConsole = watchConsole(page);
  const mark = Date.now();
  const [welcome, unwelcome] = [`Tara Bose ${mark}`, `Dev Nair ${mark}`];
  const id = await ask(request, welcome, 4);
  await ask(request, unwelcome, 5);

  // A link into the app waits for the sign-in.
  await page.goto(`${employeeApp}/visits/${id}`);
  await expect(page.getByLabel("Organization ID")).toBeVisible();
  await expectAccessible(page);
  await open(page);
  await expect(page).toHaveURL(`${employeeApp}/visits/${id}`);
  await expect(page.getByRole("heading", { name: welcome })).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByText(welcome).last()).toBeVisible();
  await page.getByLabel("Message to the visitor (optional)").fill("Ask for me at the desk.");
  await expectAccessible(page);
  await page.getByRole("button", { name: "Approve visit" }).click();
  await expect(page.getByText("Ask for me at the desk.").first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Approve" })).toBeHidden();
  await page.goBack();

  await tab(page, "Requests");
  const heading = page.getByRole("heading", { name: unwelcome });
  const more = page.getByRole("button", { name: "Show more" });
  await expect(heading.or(more).first()).toBeVisible();
  while (!(await heading.isVisible())) await more.click();
  await expectAccessible(page);
  // Browsers don't get the hint that tells a phone's screen reader whose button this is.
  await heading.locator("xpath=following::button[normalize-space()='Decline'][1]").click();
  await page.getByRole("button", { name: "Decline visit" }).click();
  await expect(page.getByText("Give a reason. The visitor sees it.")).toBeVisible();
  await page.getByLabel("Reason").fill("I am travelling that week");
  await page.getByRole("button", { name: "Decline visit" }).click();
  await expect(heading).toBeHidden();
  await expect(async () => {
    const message = await newestMessage(request, address(unwelcome), new Date(mark));
    expect(message).toContain("I am travelling that week");
  }).toPass({ timeout: 15_000 });

  await tab(page, "Notifications");
  await expect(page.getByRole("button", { name: new RegExp(welcome) }).first()).toBeVisible();
  await expectAccessible(page);
  await page
    .getByRole("button", { name: new RegExp(welcome) })
    .first()
    .click();
  await expect(page).toHaveURL(`${employeeApp}/visits/${id}`);
  await page.goBack();

  // Signing out leaves nothing behind for the next person with the phone.
  await tab(page, "Profile");
  await expectAccessible(page);
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByLabel("Organization ID")).toBeVisible();
  await page.goto(`${employeeApp}/requests`);
  await expect(page.getByLabel("Organization ID")).toBeVisible();
  checkConsole();
});

test("an employee invites a visitor, moves the visit and cancels it", async ({ page, request }) => {
  test.setTimeout(90_000);
  const checkConsole = watchConsole(page);
  const started = new Date();
  const name = `Kabir Sen ${started.getTime()}`;
  await page.goto(employeeApp);
  await open(page);
  await expect(page.getByRole("heading", { name: "Coming up" })).toBeVisible();
  await expectAccessible(page);
  await page.getByRole("button", { name: "Invite a visitor" }).click();
  await page.getByRole("button", { name: "Send invitation" }).click();
  await expect(page.getByText("Enter the visitor's name.")).toBeVisible();
  await expectAccessible(page);
  await page.getByLabel("Visitor’s full name").fill(name);
  await page.getByLabel("Email").fill(address(name));
  await page.getByLabel("Purpose").fill("Lift inspection");
  await page.getByLabel("Day").fill(dayAhead(6));
  await page.getByLabel("From").fill("09:30");
  await page.getByLabel("Until").fill("10:15");
  await page.getByRole("button", { name: "Send invitation" }).click();
  await expect(page.getByRole("heading", { name })).toBeVisible();
  expect(await newestMessage(request, address(name), started)).toContain("/booking#");

  await page.getByRole("button", { name: "Change time" }).click();
  await expect(page.getByLabel("From")).toHaveValue("09:30");
  await page.getByLabel("From").fill("11:00");
  await page.getByLabel("Until").fill("11:45");
  await expectAccessible(page);
  await page.getByRole("button", { name: "Move visit" }).click();
  await expect(page.getByText(/11:00 AM to 11:45/)).toBeVisible();
  await page.getByRole("button", { name: "Cancel visit" }).click();
  await page.getByLabel("Reason").fill("The lift is already repaired");
  await page.getByRole("button", { name: "Cancel visit" }).last().click();
  await expect(page.getByText("The lift is already repaired").first()).toBeVisible();
  // The sheet closes by itself. Going back before that would only close the sheet.
  await expect(page).toHaveURL(/\/visits\/[^/]+$/);
  await page.goBack();

  await tab(page, "Visitors");
  await page.getByRole("radio", { name: "All" }).click();
  await expect(page.getByRole("button", { name: new RegExp(name) })).toBeVisible();
  await expectAccessible(page);
  checkConsole();
});
