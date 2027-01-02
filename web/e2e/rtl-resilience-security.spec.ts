import { test, expect, button } from "./fixtures/appFixture";
import { loginProbe, phone, uid } from "./fixtures/api";
for (const [width, height] of [
  [1440, 900],
  [1024, 768],
  [390, 844],
])
  for (const dark of [false, true]) {
    test(
      "RTL " + width + "x" + height + (dark ? " dark" : " light"),
      async ({ page, app }) => {
        await page.setViewportSize({ width, height });
        await page.goto("/");
        await expect(page.locator("html")).toHaveAttribute("dir", "rtl");
        await expect(page.locator("html")).toHaveAttribute("lang", "fa");
        await page.getByLabel("ایمیل سازمانی").fill("qa@example.test");
        await page.getByLabel("رمز عبور", { exact: true }).fill(loginProbe);
        await button(page, "نمایش رمز").click();
        await expect(page.locator('[name="password"]')).toHaveAttribute(
          "type",
          "text",
        );
        await button(page, "پنهان کردن رمز").click();
        await expect
          .poll(() =>
            page.evaluate(
              () => document.documentElement.scrollWidth - innerWidth,
            ),
          )
          .toBeLessThanOrEqual(1);
        await button(page, "ورود به سامانه").click();
        await expect(button(page, "تغییر رمز عبور")).toBeVisible();
        await app.open("/contacts");
        if (dark) await button(page, "تغییر پوسته").click();
        await expect
          .poll(() => page.evaluate(() => localStorage.theme))
          .toBe(dark ? "dark" : "light");
        await page.reload();
        await page.goto("/tags");
        await page.locator('[name="slug"]').fill("phase8");
        await page.locator('[name="label_fa"]').fill("ویژه");
        await button(page, "افزودن برچسب").click();
        await expect(page.getByText("ویژه", { exact: true })).toBeVisible();
        await page.goto("/contacts");
        await page
          .getByRole("button", { name: "برچسب‌ها", exact: true })
          .first()
          .click();
        await page.getByLabel("ویژه", { exact: true }).check();
        const assigned = page.waitForResponse(
          (r) => r.url().endsWith("/tags") && r.request().method() === "PUT",
        );
        await button(page, "ذخیره برچسب‌ها").click();
        expect((await assigned).status()).toBe(200);
        const tagged = page.waitForRequest(
          (r) =>
            r.url().includes("/contacts?") &&
            new URL(r.url()).searchParams.has("tag_id"),
        );
        await page.locator('select[aria-label="برچسب"]').selectOption(uid(71));
        await tagged;
        await page.getByRole("searchbox").first().fill("۰۹۱۲");
        const searched = page.waitForRequest((r) =>
          new URL(r.url()).searchParams.has("q"),
        );
        await page.getByRole("searchbox").first().press("Enter");
        expect(
          new URL((await searched).url()).searchParams.get("q"),
        ).toBeTruthy();
        await page.goto("/segments");
        await page
          .locator("select")
          .filter({ has: page.locator('option[value="has_tag"]') })
          .first()
          .selectOption("has_tag");
        await page.getByLabel("برچسب شرط").selectOption(uid(71));
        const preview = page.waitForRequest((r) =>
          r.url().endsWith("/segments/preview"),
        );
        await button(page, "پیش‌نمایش مخاطبان").click();
        expect((await preview).postDataJSON().filter_ast.children[0]).toEqual({
          predicate: "has_tag",
          tag_id: uid(71),
        });
        await page.goto("/tags");
        await page
          .getByText("ویژه", { exact: true })
          .locator("..")
          .getByRole("button")
          .first()
          .click();
        await page.locator('[name="label_fa"]').fill("آزمایشی");
        await button(page, "ذخیره").click();
        page.once("dialog", (d) => d.accept());
        await page
          .getByText("آزمایشی", { exact: true })
          .locator("..")
          .getByRole("button")
          .last()
          .click();
        await expect(page.getByText("آزمایشی", { exact: true })).toHaveCount(0);
        await page.goto("/ocr");
        await page.locator("summary").first().click();
        await page
          .getByRole("button")
          .filter({ hasText: uid(9) })
          .first()
          .click();
        page.once("dialog", (d) => d.accept());
        await page
          .getByRole("button", { name: "لغو دسته", exact: true })
          .click();
        await expect(
          page
            .getByText(
              /تصویر پاک شد|تصویر حذف شد|تصاویر حذف شدند|تصویر حذف شده/,
            )
            .first(),
        ).toBeVisible();
        await page.goto("/otp");
        await button(page, "ارسال‌ها").click();
        await expect(page.getByText(/^[+]989[*]{3}0000$/)).toBeVisible();
        const filtered = page.waitForResponse((res) => {
          const u = new URL(res.url());
          return (
            u.pathname.endsWith("/otp/dispatches") &&
            u.searchParams.get("status") === "FAILED" &&
            res.ok()
          );
        });
        await page.getByLabel("وضعیت ارسال").selectOption("FAILED");
        await filtered;
        await page.goto("/analytics");
        const scopedReport = page.waitForResponse((res) => {
          const url = new URL(res.url());
          return (
            url.pathname.endsWith("/reports/costs") &&
            url.searchParams.get("business_id") === uid(1) &&
            res.ok()
          );
        });
        await page.getByLabel("کسب‌وکار فعال").selectOption({ index: 1 });
        await button(page, "هزینه و اعتبار").click();
        await expect(page.getByText("GSM-7", { exact: true })).toBeVisible();
        await expect(page.getByText("UCS-2", { exact: true })).toBeVisible();
        await scopedReport;
        await page.getByLabel("کسب‌وکار فعال").selectOption({ index: 0 });

        for (const [route, ready] of Object.entries({
          contacts: phone,
          businesses: "go.example.test",
          ["businesses/" + uid(1)]: "shop.example.test",
          tags: "افزودن برچسب",
          attributes: "امتیاز",
          segments: "گروه‌های ذخیره‌شده",
          campaigns: "بهار",
          ocr: "دسته جدید",
          otp: "portal",
          analytics: "تهران",
        })) {
          await page.goto("/" + route);
          const target = page.getByText(ready, { exact: true }).first();
          await expect(target).toBeVisible();
          if (route === "contacts" || route.startsWith("businesses"))
            await expect(target).toHaveCSS("direction", "ltr");
          await page.evaluate(() => document.fonts.ready.then(() => true));
          const html = page.locator("html");
          await expect(html).toHaveAttribute("lang", "fa");
          await expect(html).toHaveAttribute("dir", "rtl");
          expect(
            await html.evaluate((el) => el.classList.contains("dark")),
          ).toBe(dark);
          expect
            .soft(
              await html.evaluate((el) => el.scrollWidth - el.clientWidth),
              route,
            )
            .toBeLessThanOrEqual(1);
        }
      },
    );
  }
test("@live-smoke production sign-in and protected route", async ({
  page,
  baseURL,
}) => {
  async function layout() {
    const html = page.locator("html");
    await expect(html).toHaveAttribute("lang", "fa");
    await expect(html).toHaveAttribute("dir", "rtl");
    await page.evaluate(() => document.fonts.ready.then(() => true));
    expect(
      await html.evaluate((el) => el.scrollWidth - el.clientWidth),
    ).toBeLessThanOrEqual(1);
  }
  expect((await page.goto("/"))?.status()).toBe(200);
  await expect(page.getByLabel("ایمیل سازمانی")).toBeVisible();
  await expect(page.getByLabel("رمز عبور", { exact: true })).toBeVisible();
  await expect(button(page, "ورود به سامانه")).toBeVisible();
  await layout();
  const response = await page.request.get("/api/v1/auth/me", {
    maxRedirects: 0,
  });
  expect(response.status()).toBe(401);
  expect(response.headers()["content-type"]).toContain(
    "application/problem+json",
  );
  const problem = await response.json();
  expect(
    problem.status === 401 &&
      problem.error_code === "ERR-AUTH-001" &&
      !!problem.type &&
      !!problem.title,
  ).toBeTruthy();

  const token = process.env.PLAYWRIGHT_LIVE_TOKEN;
  if (!token) return;
  // Only expose the credential in the approved top-level page's memory.
  await page.addInitScript(
    ({ origin, bearer }) => {
      if (location.origin !== origin || window !== window.top) return;
      const read = Storage.prototype.getItem;
      Storage.prototype.getItem = function (key) {
        return this === sessionStorage && key === "hub.jwt"
          ? bearer
          : read.call(this, key);
      };
    },
    { origin: new URL(baseURL!).origin, bearer: token },
  );
  for (const path of ["/businesses", "/contacts"]) {
    const requests = ["/auth/me", path].map((endpoint) =>
      page.waitForResponse(
        (r) =>
          r.request().method() === "GET" &&
          new URL(r.url()).pathname === "/api/v1" + endpoint,
      ),
    );
    await page.goto(path);
    for (const res of await Promise.all(requests))
      expect(res.status()).toBe(200);
    await expect(page).toHaveURL(new URL(path, baseURL).href);
    await expect(page.locator("h1").first()).toBeVisible();
    await page.waitForLoadState("networkidle");
    await layout();
  }
});
