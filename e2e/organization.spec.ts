import { expect, test } from "@playwright/test";

import {
  acceptInvitation,
  admin,
  expectAccessible,
  joinAsAdministrator,
  password,
  signIn,
  watchConsole,
} from "./support";

test("an administrator sets up the organization and its people", async ({
  page,
  request,
  browser,
}) => {
  test.setTimeout(90_000);
  const checkConsole = watchConsole(page, /status of (401|409|422)/);
  const slug = await joinAsAdministrator(page, request);

  // Places, from a department down to a floor.
  await page.getByRole("link", { name: "Organization" }).click();
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Add department" }).click();
  await expectAccessible(page);
  await dialog.getByRole("button", { name: "Add department" }).click();
  await expect(dialog.getByText("Enter a name.")).toBeVisible();
  await dialog.getByLabel("Name", { exact: true }).fill("Research");
  await dialog.getByRole("button", { name: "Add department" }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole("button", { name: "Add building: Main office" }).click();
  await dialog.getByLabel("Name").fill("Block A");
  await dialog.getByRole("button", { name: "Add building" }).click();
  await page.getByRole("button", { name: "Add floor: Block A" }).click();
  await dialog.getByLabel("Name").fill("Laboratories");
  await dialog.getByLabel("Level").fill("2");
  await dialog.getByRole("button", { name: "Add floor" }).click();
  await expect(page.getByRole("img", { name: "Level 2" })).toBeVisible();
  await expectAccessible(page);

  await page.getByRole("button", { name: "Edit: Block A" }).click();
  await dialog.getByLabel("Status").selectOption("inactive");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog.getByRole("alert")).toContainText("active floors");
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();

  await page.getByRole("link", { name: "Settings" }).click();
  await page.getByLabel("Days to keep identity documents").fill("0");
  await page.getByRole("button", { name: "Save rules" }).click();
  await expect(page.getByText(/^Enter a number of days/)).toBeVisible();
  await page.getByLabel("Days to keep identity documents").fill("30");
  await page.getByLabel(/^Days to keep a visitor’s details/).fill("180");
  await page.getByRole("button", { name: "Save rules" }).click();
  await expect(page.getByText("Rules saved.")).toBeVisible();
  await expectAccessible(page);

  // A person, from the invitation to their first sign-in.
  await page.getByRole("link", { name: "Employees" }).click();
  await page.getByRole("link", { name: "Add employee" }).click();
  await page.getByLabel("Full name").fill("Nila Bose");
  await page.getByLabel("Work email").fill("nila");
  await page.getByLabel("Department (optional)").selectOption("Research");
  await page.getByLabel("Main location").selectOption("Main office");
  await expectAccessible(page);
  await page.getByRole("button", { name: "Add employee" }).click();
  await expect(page.getByText("Enter a valid email address.")).toBeVisible();
  const email = `nila@${slug}.example`;
  await page.getByLabel("Work email").fill(email);
  const invited = new Date();
  await page.getByRole("button", { name: "Add employee" }).click();
  await expect(page.getByText("Invited, has not joined yet")).toBeVisible();
  await expectAccessible(page);

  const theirs = await (await browser.newContext()).newPage();
  await acceptInvitation(theirs, request, email, invited);
  await signIn(theirs, slug, email, password);
  // Somebody who only receives visitors starts with those.
  await expect(theirs.getByRole("heading", { name: "Your visitors" })).toBeVisible();
  await expect(theirs.getByRole("link", { name: "Employees" })).toBeHidden();

  // A second role, at one place only.
  await page.reload();
  await expect(page.getByText("Active, with an account")).toBeVisible();
  await page.getByLabel("Reception", { exact: true }).check();
  await page.getByLabel("Where Reception applies").selectOption("Only some places");
  await expect(page.getByText("Choose at least one place")).toBeVisible();
  const roles = page.getByRole("region", { name: "Roles" });
  await roles.getByLabel("Main office").check();
  await expectAccessible(page);
  const saved = page.waitForResponse(/\/roles$/);
  await roles.getByRole("button", { name: "Save roles" }).click();
  await saved;
  await page.reload();
  await expect(roles.getByLabel("Main office")).toBeChecked();

  // The role took effect, and leaving takes everything away.
  await theirs.reload();
  await signIn(theirs, slug, email, password);
  await expect(theirs.getByRole("link", { name: "Employees" })).toBeVisible();
  await page.getByRole("button", { name: "Deactivate" }).click();
  await expectAccessible(page);
  await page.getByRole("dialog").getByRole("button", { name: "Deactivate" }).click();
  await expect(page.getByText("Inactive", { exact: true })).toBeVisible();
  await theirs.reload();
  await expect(theirs.getByRole("heading", { name: "Sign in" })).toBeVisible();

  // A list of people, first with a mistake.
  await page.getByRole("link", { name: "All employees" }).click();
  await page.getByRole("link", { name: "Import from a file" }).click();
  const csv = (...lines: string[]) => ({
    name: "people.csv",
    mimeType: "text/csv",
    buffer: Buffer.from(["full_name,work_email,department", ...lines].join("\n")),
  });
  const file = page.getByLabel("File", { exact: true });
  await file.setInputFiles(csv(`Om Rao,om@${slug}.example,Research`, `Zara Ali,zara,Sales`));
  await expect(page.getByText("people.csv has 2 things to correct")).toBeVisible();
  await expect(page.getByRole("row", { name: /3 department/ })).toBeVisible();
  await expectAccessible(page);
  await file.setInputFiles(
    csv(`Om Rao,om@${slug}.example,Research`, `Zara Ali,zara@${slug}.example,`),
  );
  await page.getByRole("button", { name: "Add 2 people" }).click();
  await expect(page.getByRole("heading", { name: "Added 2 people" })).toBeVisible();
  await page.getByRole("link", { name: "See the employees" }).click();
  await page.getByLabel("Name, email, mobile or code").fill("zar");
  await expect(page.getByRole("link", { name: "Zara Ali" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Om Rao" })).toBeHidden();
  await expect(page).toHaveURL(/search=zar/);
  await expectAccessible(page);
  checkConsole();
});
