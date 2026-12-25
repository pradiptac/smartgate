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

export default defineConfig({
  testDir: "e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  reporter: "list",
  use: {
    trace: "retain-on-failure",
    actionTimeout: 10_000,
    launchOptions: {
      executablePath: process.env.CHROMIUM_PATH,
      // Answers the question for the camera, and shows a moving test picture.
      args: ["--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream"],
    },
  },
  projects: [
    {
      name: "desktop",
      testIgnore: "visitor.spec.ts",
      use: { ...devices["Desktop Chrome"], viewport: { width: 1366, height: 768 } },
    },
    { name: "phone", testMatch: "visitor.spec.ts", use: devices["Pixel 7"] },
  ],
  webServer: [
    { command: "make api", url: "http://localhost:8080/readyz", reuseExistingServer },
    { command: "make worker", reuseExistingServer, wait: { stdout: /worker started/ } },
    web("admin-web", 3000),
    web("reception-web", 3001),
    web("visitor-pwa", 3002),
  ],
});
