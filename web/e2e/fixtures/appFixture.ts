import { test as base, expect, type Page } from "@playwright/test";
import { loginProbe, fixtures, phone, jwt, secret } from "./api";
export { expect };
export const button = (page: Page, name: string) =>
  page.getByRole("button", { name, exact: true });
export const test = base.extend<{
  app: {
    state: ReturnType<typeof fixtures>["state"];
    open: (path: string, role?: string) => Promise<void>;
  };
}>({
  app: [
    async ({ page, context, baseURL }, use) => {
      const live = process.env.PLAYWRIGHT_LIVE === "1";
      const origin = new URL(baseURL!).origin;
      const { state, serve } = fixtures();
      const issues: string[] = [];
      const inspections: Promise<void>[] = [];
      function inspect(value: string) {
        if (
          live &&
          process.env.PLAYWRIGHT_LIVE_TOKEN &&
          value.includes(process.env.PLAYWRIGHT_LIVE_TOKEN)
        )
          issues.push("live credential in console");
        value = value.replace(/[۰-۹٠-٩]/g, (c) => String(c.charCodeAt(0) & 15));
        if (
          [loginProbe, phone, phone.slice(3), jwt, secret].some((s) =>
            value.includes(s),
          ) ||
          /x-api-key|bearer\s+\S+|eyJ[\w-]+\.[\w-]+\.|(?:\+98|0)9\d{9}/i.test(
            value,
          )
        )
          issues.push("sensitive console output");
      }
      // A rejected HTTP response produces a Chromium network diagnostic as
      // well as the application's RFC 7807 banner. Match only the tested URLs.
      const negative = new Map<string, number>();
      context.on("response", (r) => {
        const path = new URL(r.url()).pathname;
        if (
          !live &&
          ((r.status() === 401 && path === "/api/v1/auth/login") ||
            (r.status() === 409 && path.endsWith("/domains")) ||
            (r.status() === 412 && path.includes("/otp/client-apps/")) ||
            (r.status() === 422 && path.endsWith("/otp/templates")))
        )
          negative.set(r.url(), r.status());
      });
      context.on("weberror", () => issues.push("uncaught page exception"));
      context.on("console", (msg) => {
        inspect(msg.text());
        for (const arg of msg.args()) {
          inspections.push(
            arg
              .jsonValue()
              .then((value) => inspect(JSON.stringify(value) ?? ""))
              .catch(() => {
                issues.push("uninspectable console data");
              }),
          );
        }
        if (msg.type() === "error") {
          const url = msg.location().url;
          const status = negative.get(url);
          if (
            status &&
            msg.args().length === 0 &&
            msg
              .text()
              .startsWith(
                "Failed to load resource: the server responded with a status of " +
                  status,
              )
          ) {
            negative.delete(url);
            return;
          }
          issues.push("console error");
        }
      });
      await context.route("**/*", async (route) => {
        const url = new URL(route.request().url());
        if (url.origin !== origin) {
          issues.push("external request");
          return route.abort();
        }
        if (live && !["GET", "HEAD"].includes(route.request().method())) {
          issues.push("unexpected write in live smoke");
          return route.abort();
        }
        if (!live && url.pathname.startsWith("/api/v1/")) return serve(route);
        return route.continue();
      });
      await context.routeWebSocket("**/*", (socket) => {
        issues.push("unexpected websocket");
        socket.close();
      });
      await use({
        state,
        open: async (path, role = "PLATFORM_ADMIN") => {
          if (live)
            throw Error("Synthetic authentication prohibited in live mode");
          state.role = role;
          await page.addInitScript(
            (token) => sessionStorage.setItem("hub.jwt", token),
            jwt,
          );
          await page.goto(path);
          await expect(page.locator("header")).toBeVisible();
        },
      });
      await Promise.all(inspections);
      expect(state.unexpected, "unhandled API requests").toBe(0);
      expect(issues, "network and console hygiene").toEqual([]);
    },
    { auto: true },
  ],
});
