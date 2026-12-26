import { globSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { fromServer, hi } from "./hi";
import { english, makeWords, preferred } from "./index";

const root = join(import.meta.dirname, "../../..");
const read = (pattern: string) =>
  globSync(pattern, { cwd: root, exclude: ["**/node_modules/**", "**/*.test.*", "**/*_test.go"] })
    .map((file) => readFileSync(join(root, file), "utf8"))
    .join("\n");
const names = (text: string) => (text.match(/\{\w+\}/g) ?? []).sort();
const hindi = makeWords("hi", hi);

describe("the Hindi texts", () => {
  it.each(Object.entries(hi))("keep the names and the end of: %s", (key, text) => {
    expect(names(text)).toEqual(names(key));
    // SMS and the like are written with Latin letters in Hindi too.
    if (key !== "Text message") expect(text).toMatch(/[\u0900-\u097f]/);
    expect(/[.?:]$/.test(key)).toBe(/[।?:]$/.test(text));
  });

  it("are all in use", () => {
    const apps = read(
      "{apps/{visitor-pwa,security-mobile},packages/{visits,web-ui,mobile-ui}}/src/**/*.{ts,tsx}",
    );
    const code = apps + read("packages/api-client/src/errors.ts");
    const unused = Object.keys(hi).filter(
      (key) => !(key in fromServer) && !code.includes(`"${key}"`),
    );
    expect(unused).toEqual([]);
  });

  it("cover every fault that the apps find themselves", () => {
    const code = read(
      "{apps/{visitor-pwa,security-mobile},packages/{visits,mobile-ui,api-client}}/src/**/*.{ts,tsx}",
    );
    const faults = (code + read("packages/web-ui/src/upload.tsx")).matchAll(
      /new ApiError\(\s*[\w.]+,\s*"[A-Z_]+",\s*"([^"]+)"/g,
    );
    const messages = [...faults].map(([, message]) => message!);
    expect(messages.length).toBeGreaterThan(5);
    expect(messages.filter((message) => !(message in hi))).toEqual([]);
  });
});

describe("the messages of the server", () => {
  const internal = "backend/internal";

  it("are still what the server says", () => {
    const code = read(`${internal}/**/*.go`);
    const gone = Object.keys(fromServer).filter((message) =>
      message.split("{number}").some((part) => !code.includes(part)),
    );
    expect(gone).toEqual([]);
  });

  it("are all translated where visitors and guards meet them", () => {
    const code = read(
      `${internal}/{apperr/apperr,auth/auth,auth/mfa,booking/booking,booking/public,contact/verification,device/device,document/document,emergency/emergency,gate/gate}.go`,
    );
    // Whoever uses an app never sees these: they are about the app itself, or for administrators.
    const others =
      /Idempotency-Key|key was used|client type|platform|privacy notice for|hours from|hidden characters\.$/;
    const messages = [...code.matchAll(/"([A-Z][^"]*[a-z][^"]* [^"]*[.?])"/g)]
      .map(([, message]) => message!.replace("%d", "{number}"))
      .filter((message) => !others.test(message));
    expect(messages.length).toBeGreaterThan(50);
    expect(messages.filter((message) => !(message in hi))).toEqual([]);
  });
});

describe("words", () => {
  it("fills in values as they are", () => {
    expect(english.t("Pass for {name}", { name: "{name} $&" })).toBe("Pass for {name} $&");
    expect(hindi.t("Pass for {name}", { name: "मीरा" })).toBe("मीरा का पास");
  });

  it("translates what the server says, with its numbers", () => {
    expect(hindi.tell("This cannot be empty.")).toBe("इसे खाली नहीं छोड़ सकते।");
    expect(hindi.tell("Bring at most 10 people.")).toContain("10 लोगों");
    expect(hindi.tell("Choose a file of at most 10 MB.")).toContain("10 MB");
  });

  it("leaves alone what it does not know", () => {
    for (const text of ["The scan was blurred", "toString", "Room 12"]) {
      expect(hindi.tell(text)).toBe(text);
    }
    expect(english.tell("This cannot be empty.")).toBe("This cannot be empty.");
  });
});

describe("the language of a browser", () => {
  it.each([
    ["hi-IN,hi;q=0.9,en;q=0.8", "hi"],
    ["en-IN,en;q=0.9,hi;q=0.8", "en"],
    ["ta-IN,ta;q=0.9,hi;q=0.7,en;q=0.3", "hi"],
    ["en;q=0.4, hi;q=0.6", "hi"],
    ["en;q=0.4, hi;q=0", "en"],
    ["fr-FR", "en"],
    ["constructor,;;q=,", "en"],
    ["", "en"],
    [null, "en"],
  ])("%s is %s", (accepted, language) => expect(preferred(accepted)).toBe(language));
});
