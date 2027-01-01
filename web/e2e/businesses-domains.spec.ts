import { test, expect, button } from "./fixtures/appFixture";
import { uid } from "./fixtures/api";
test("business creation and update", async ({ app, page }) => {
  await app.open("/businesses");
  await expect(page.getByText("go.example.test")).toHaveCSS("direction", "ltr");
  await button(page, "کسب‌وکار جدید").click();
  await page.getByLabel("نام فارسی").fill("آزمایش");
  await page.getByLabel("کد", { exact: true }).fill("second");
  await button(page, "ذخیره").click();
  await expect(
    page.getByRole("row").filter({ hasText: "second" }),
  ).toBeVisible();
  await button(page, "ویرایش").first().click();
  await page.getByLabel("نام فارسی").fill("نمونه جدید");
  await button(page, "ذخیره").click();
  await expect(
    page.getByRole("row").filter({ hasText: "نمونه جدید" }),
  ).toBeVisible();
});
test("exclusive host, verification, suspension and removal", async ({
  app,
  page,
}) => {
  await app.open("/businesses/" + uid(1));
  await button(page, "ثبت دامنه").first().click();
  await page.getByLabel("نام دامنه").fill("go.example.test");
  await button(page, "ثبت").click();
  await expect(page.getByRole("alert")).toContainText("ERR-BIZ-002");
  await expect(page.getByRole("alert")).toContainText("قبلاً");
  await page.getByLabel("نام دامنه").fill("new.example.test");
  await button(page, "ثبت").click();
  const row = page.getByRole("row").filter({ hasText: "new.example.test" });
  await row.getByText("راستی‌آزمایی DNS/TLS").click();
  await expect(row).toContainText("DNS تأیید شده");
  await row.getByText("تعلیق").click();
  await expect(row).toContainText("معلق");
  page.once("dialog", (d) => d.accept());
  await row.getByLabel("حذف دامنه").click();
  await expect(row).toHaveCount(0);
});
test("INV-001 only promotional assignments", async ({ app, page }) => {
  await app.open("/businesses/" + uid(1));
  await button(page, "خطوط ارسال مجاز").click();
  await expect(page.getByRole("checkbox", { name: /30002/ })).toBeDisabled();
  const promo = page.getByRole("checkbox", { name: /30001/ });
  await promo.uncheck();
  await promo.check();
  await page.getByRole("checkbox", { name: "پیش‌فرض" }).first().check();
  const sent = page.waitForRequest(
    (r) => r.method() === "PUT" && r.url().endsWith("/sender-lines"),
  );
  await button(page, "ذخیره خطوط").click();
  expect((await sent).postDataJSON()).toEqual({
    sender_lines: [{ sender_line_id: uid(20), is_default: true }],
  });
  await expect(page.getByText("ذخیره شد")).toBeVisible();
});
