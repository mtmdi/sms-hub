import { test, expect, button } from "./fixtures/appFixture";
import { uid } from "./fixtures/api";
test("canonical mobile, Jalali conversion and contact edit", async ({
  app,
  page,
}) => {
  await app.open("/contacts");
  await button(page, "مخاطب جدید").first().click();
  await page.locator('input[type="tel"]').fill("۰۹۱۲۰۰۰۰۰۰۱");
  await page.locator('[name="first_name"]').fill("جدید");
  await page.getByLabel(/تولد شمسی/).fill("1370/05/21");
  await page.getByLabel("امتیاز").fill("19");
  const create = page.waitForRequest(
    (r) => r.method() === "POST" && r.url().endsWith("/contacts"),
  );
  await button(page, "ذخیره").click();
  const body = (await create).postDataJSON();
  expect(body).toMatchObject({
    phone_e164: "+98912" + "0000001",
    birth_date: "1991-08-12",
    custom_attributes: { score: 19 },
  });
  expect(body).not.toHaveProperty("age");
  await expect(page.getByRole("cell", { name: "جدید" })).toBeVisible();
  await button(page, "ویرایش مخاطب").first().click();
  await page.locator('[name="first_name"]').fill("ویرایش");
  await button(page, "ذخیره").click();
  await expect(page.getByText("ویرایش نمونه")).toBeVisible();
});
test("API-CRM-08 business-only suppression", async ({ page, app }) => {
  await app.open("/contacts");
  await page.getByLabel("کسب‌وکار فعال").selectOption(uid(1));
  page.once("dialog", (d) => d.accept());
  const post = page.waitForRequest((r) => r.url().endsWith("/opt-out"));
  await button(page, "لغو تبلیغات").click();
  expect((await post).postDataJSON()).toEqual({ business_id: uid(1) });
});
test("attribute registry", async ({ page, app }) => {
  await app.open("/attributes");
  await button(page, "ویژگی جدید").first().click();
  await page.getByLabel("عنوان فارسی").fill("رتبه");
  await page.getByLabel("کلید").fill("rank");
  await page.getByLabel("نوع داده").selectOption("NUMBER");
  await button(page, "ذخیره").click();
  await expect(page.getByRole("row").filter({ hasText: "rank" })).toContainText(
    "عدد",
  );
});
test("recursive AST and four preview counts", async ({ page, app }) => {
  await app.open("/segments");
  await button(page, "گروه").click();
  await page.getByLabel("منطق گروه").last().selectOption("OR");
  await page.getByLabel("مقدار", { exact: true }).last().selectOption("FEMALE");
  const post = page.waitForRequest((r) =>
    r.url().endsWith("/segments/preview"),
  );
  await button(page, "پیش‌نمایش مخاطبان").click();
  expect((await post).postDataJSON().filter_ast).toMatchObject({
    op: "AND",
    children: [
      { field: "gender" },
      { op: "OR", children: [{ value: "FEMALE" }] },
    ],
  });
  for (const n of ["۴۲۰", "۲۰", "۵۰", "۳۵۰"])
    await expect(page.getByText(n, { exact: true })).toBeVisible();
});
