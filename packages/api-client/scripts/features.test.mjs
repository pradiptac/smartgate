import { globSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "vitest";

const root = join(import.meta.dirname, "../../..");
const read = (path) => readFileSync(join(root, path), "utf8");
const features = read("FEATURES.md");
const all = (path, pattern) => [...read(path).matchAll(pattern)].map(([, name]) => name);

// Nobody can test that the text is right. This notices a page or a report that it leaves out.
test.each(["admin-web", "reception-web"])("FEATURES.md names every page of %s", (app) => {
  const pages = all(`apps/${app}/src/app/(staff)/layout.tsx`, /label: "([^"]+)"/g);
  expect(pages.length).toBeGreaterThan(5);
  expect(pages.filter((name) => !features.includes(`**${name}**`))).toEqual([]);
});

test("FEATURES.md names every report", () => {
  const reports = globSync("backend/internal/report/*.go", { cwd: root }).flatMap((file) =>
    all(file, /Key: "\w+", Title: "([^"]+)"/g),
  );
  expect(reports.length).toBeGreaterThan(5);
  expect(reports.filter((name) => !features.includes(`\n- ${name}`))).toEqual([]);
});
