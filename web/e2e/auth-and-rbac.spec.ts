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
        await button(page, "ورود سازمانی (OIDC)").click();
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
  await button(page, "ورود سازمانی (OIDC)").click();
  await page.getByLabel("کد ورود سازمانی").fill("expired");
  await page.locator('[name="code_verifier"]').fill("a".repeat(48));
  await button(page, "ورود").click();
  await expect(page.getByRole("alert")).toContainText("کد ورود معتبر نیست");
  await expect(page.getByRole("alert")).toContainText("ERR-AUTH-003");
  await expect(page.locator("header")).toHaveCount(0);
});

for (const role of ["MARKETING_OPERATOR", "ANALYST_VIEWER"]) {
  test("business switcher for " + role, async ({ page, app }) => {
    await app.open(
      role === "MARKETING_OPERATOR" ? "/contacts" : "/analytics",
      role,
    );
    const selector = page.getByLabel("کسب‌وکار فعال");
    await expect(selector).toBeVisible();
    await expect(selector.locator("option")).toHaveCount(2);
    await selector.selectOption({ index: 1 });
    await expect(selector).not.toHaveValue("");
  });
}
test("live geography and scoped campaign queries", async ({ page, app }) => {
  await app.open("/contacts");
  const city = page.waitForRequest((r) =>
    r.url().includes("/geo/cities?province_id=28"),
  );
  await page.getByLabel("استان", { exact: true }).selectOption("28");
  await city;
  await expect(
    page.getByLabel("شهر", { exact: true }).locator("option"),
  ).toHaveCount(2);
  await page.locator('a[href="/campaigns"]').click();
  const scoped = page.waitForRequest((r) =>
    r.url().includes("/campaigns?business_id="),
  );
  await page.getByLabel("کسب‌وکار فعال").selectOption({ index: 1 });
  expect(new URL((await scoped).url()).searchParams.get("business_id")).toBe(
    await page.getByLabel("کسب‌وکار فعال").inputValue(),
  );
});

test("local login and change require fresh credentials", async ({ page }) => {
  await page.goto("/");
  await page.getByLabel("ایمیل سازمانی").fill("qa@example.test");
  await page.getByLabel("رمز عبور", { exact: true }).fill(crypto.randomUUID());
  await button(page, "ورود به سامانه").click();
  await button(page, "تغییر رمز عبور").click();
  const fresh = crypto.randomUUID();
  await page.getByLabel("رمز عبور فعلی").fill(crypto.randomUUID());
  await page.getByLabel("رمز عبور جدید", { exact: true }).fill(fresh);
  await page.getByLabel("تکرار رمز عبور جدید").fill(fresh);
  await button(page, "ذخیره رمز جدید").click();
  await expect(page.getByLabel("ایمیل سازمانی")).toBeVisible();
});
