import { defineConfig } from "@playwright/test";
const live = process.env.PLAYWRIGHT_LIVE === "1";
const baseURL = live
  ? process.env.PLAYWRIGHT_BASE_URL
  : "http://127.0.0.1:4173";
if (
  !baseURL ||
  !/^https?:$/.test(new URL(baseURL).protocol) ||
  new URL(baseURL).username ||
  new URL(baseURL).password
)
  throw Error(
    "Set PLAYWRIGHT_BASE_URL to an HTTP(S) origin without credentials",
  );
export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  workers: process.env.CI ? 2 : 3,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  grep: live ? /@live-smoke/ : undefined,
  grepInvert: live ? undefined : /@live-smoke/,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL,
    headless: true,
    locale: "fa-IR",
    timezoneId: "Asia/Tehran",
    serviceWorkers: "block",
    trace: live ? "off" : "on-first-retry",
    screenshot: live ? "off" : "only-on-failure",
    viewport: { width: 1440, height: 900 },
  },
  projects: [{ name: "chromium", use: { browserName: "chromium" } }],
  webServer: live
    ? undefined
    : {
        command: "npm run preview -- --host 127.0.0.1 --port 4173 --strictPort",
        url: baseURL,
        reuseExistingServer: false,
      },
});
