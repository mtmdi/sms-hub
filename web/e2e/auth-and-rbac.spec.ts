import { test, expect, button } from "./fixtures/appFixture";
import { jwt } from "./fixtures/api";
for (const manual of [true, false])
  test(
    manual ? "JWT hydration and logout" : "PKCE exchange contract",
    async ({ page }) => {
      await page.goto("/contacts");
      if (manual) {
        await button(page, "ورود با توکن موجود").click();
        await page.getByLabel("توکن دسترسی سازمانی").fill(jwt);
      } else {
        await page.getByLabel("کد ورود سازمانی").fill("synthetic");
        await page.locator('[name="code_verifier"]').fill("a".repeat(48));
      }
      await button(page, "ورود").click();
      await expect(page.getByText("آزمایشی نمونه")).toBeVisible();
      await page.reload();
      await expect(page.getByText("آزمایشی نمونه")).toBeVisible();
      await button(page, "خروج").click();
      await expect(page.getByText("ورود به پیامک سازمانی")).toBeVisible();
      expect(
        await page.evaluate(() => sessionStorage.getItem("hub.jwt") === null),
      ).toBe(true);
    },
  );
for (const [role, path] of [
  ["PLATFORM_ADMIN", "/otp"],
  ["MARKETING_OPERATOR", "/contacts"],
  ["ANALYST_VIEWER", "/analytics"],
])
  test("route guard " + role, async ({ page, app }) => {
    await app.open("/otp", role);
    await expect(page).toHaveURL(new RegExp(path + "$"));
    if (role === "PLATFORM_ADMIN")
      await expect(button(page, "برنامه جدید")).toBeVisible();
    else
      await expect(
        page.locator('a[href="/otp"],a[href="/businesses"]'),
      ).toHaveCount(0);
    if (role === "ANALYST_VIEWER")
      await expect(page.getByText("دسترسی گزارش فعال نیست.")).toBeVisible();
  });
test("localized RFC 7807 login rejection", async ({ page }) => {
  await page.goto("/contacts");
  await page.getByLabel("کد ورود سازمانی").fill("expired");
  await page.locator('[name="code_verifier"]').fill("a".repeat(48));
  await button(page, "ورود").click();
  await expect(page.getByRole("alert")).toContainText("کد ورود معتبر نیست");
  await expect(page.getByRole("alert")).toContainText("ERR-AUTH-003");
  await expect(page.locator("header")).toHaveCount(0);
});
