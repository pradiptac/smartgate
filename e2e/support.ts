import AxeBuilder from "@axe-core/playwright";
import { expect, type APIRequestContext, type Page } from "@playwright/test";

export const admin = "http://localhost:3000";
export const reception = "http://localhost:3001";
export const visitor = "http://localhost:3002";
const mailbox = "http://localhost:8025/api/v1";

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
  const { violations } = await new AxeBuilder({ page }).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join(", ")}`)).toEqual([]);
}

/** Fails the test if the browser reports an error, such as a blocked script. */
export function watchConsole(page: Page, allowed = /status of (401|422)/) {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  page.on("console", (message) => {
    if (message.type() === "error" && !allowed.test(message.text())) errors.push(message.text());
  });
  return () => expect(errors).toEqual([]);
}
