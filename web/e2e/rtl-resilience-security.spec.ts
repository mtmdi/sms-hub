import { test, expect, button } from "./fixtures/appFixture";
import { phone, uid } from "./fixtures/api";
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
        await app.open("/contacts");
        if (dark) await button(page, "تغییر پوسته").click();
        await expect
          .poll(() => page.evaluate(() => localStorage.theme))
          .toBe(dark ? "dark" : "light");
        await page.reload();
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
          if (route !== "contacts") await page.goto("/" + route);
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
test("@live-smoke production sign-in and protected route", async ({ page }) => {
  await page.goto("/contacts");
  await expect(page.getByLabel("کد ورود سازمانی")).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("dir", "rtl");
  const response = await page.request.get("/api/v1/auth/me", {
    maxRedirects: 0,
  });
  expect(response.status()).toBe(401);
});
