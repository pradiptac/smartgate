import { defineConfig, devices } from "@playwright/test";

/**
 * Runs the real API, worker and web apps. Before the first run: make services migrate demo,
 * then pnpm build. The mailbox stands in for email and SMS providers.
 */
const reuseExistingServer = !process.env.CI;
const web = (name: string, port: number) => ({
  command: `pnpm --filter ${name} start`,
  url: `http://localhost:${port}`,
  reuseExistingServer,
});

const onPhones = ["visitor.spec.ts", "employee.spec.ts", "security.spec.ts"];
/** On phones these are apps, not pages, so Safari and Firefox do not matter to them. */
const apps = ["employee.spec.ts", "security.spec.ts"];
const wide = { width: 1366, height: 768 };
const chromium = {
  launchOptions: {
    executablePath: process.env.CHROMIUM_PATH,
    // Answers the question for the camera, and shows a moving test picture.
    args: ["--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream"],
  },
};
/** The same code as on a phone, in the browser build of a mobile app. */
const mobile = (name: string, port: number) => ({
  command: `node e2e/serve-app.mjs apps/${name}/dist/web ${port}`,
  url: `http://localhost:${port}`,
  reuseExistingServer,
});

export default defineConfig({
  testDir: "e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  reporter: "list",
  // The clock of the computer is that of the demo location, as at a real desk.
  use: { trace: "retain-on-failure", actionTimeout: 10_000, timezoneId: "Asia/Kolkata" },
  // `pnpm e2e` runs the first two. Each other browser has a command, and a job in CI, of its own.
  projects: [
    {
      name: "desktop",
      testIgnore: onPhones,
      use: { ...devices["Desktop Chrome"], viewport: wide, ...chromium },
    },
    { name: "phone", testMatch: onPhones, use: { ...devices["Pixel 7"], ...chromium } },
    {
      name: "safari",
      testIgnore: onPhones,
      use: { ...devices["Desktop Safari"], viewport: wide },
    },
    { name: "iphone", testMatch: "visitor.spec.ts", use: devices["iPhone 15"] },
    {
      name: "firefox",
      testIgnore: apps,
      use: { ...devices["Desktop Firefox"], viewport: wide },
    },
  ],
  webServer: [
    {
      command: "make api",
      url: "http://localhost:8080/readyz",
      env: { GATEPASS_MICROSOFT_LOGIN_URL: "http://localhost:3005" },
      reuseExistingServer,
    },
    {
      command: "node e2e/company-provider.mjs 3005",
      url: "http://localhost:3005",
      reuseExistingServer,
    },
    { command: "make worker", reuseExistingServer, wait: { stdout: /worker started/ } },
    web("admin-web", 3000),
    web("reception-web", 3001),
    web("visitor-pwa", 3002),
    mobile("employee-mobile", 3003),
    mobile("security-mobile", 3004),
  ],
});
