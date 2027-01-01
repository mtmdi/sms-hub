import { test, expect, button } from "./fixtures/appFixture";
import { uid, phone, secret, pixel } from "./fixtures/api";
test("INV-003 rendered suffix, ZWNJ and API-OQ-01", async ({ page, app }) => {
  await app.open("/campaigns");
  await button(page, "کمپین جدید").click();
  const d = page.getByRole("dialog");
  await d.getByLabel(/کسب‌وکار/).selectOption(uid(1));
  await d.getByLabel(/خط تبلیغاتی/).selectOption(uid(20));
  await d.getByLabel(/دامنه کوتاه/).selectOption(uid(2));
  await d.getByLabel(/گروه مخاطبان/).selectOption(uid(7));
  await d.getByLabel("نام کمپین").fill("آزمون");
  const msg = d.locator("textarea");
  await msg.fill("a".repeat(64));
  await expect(d.locator("article")).toContainText("GSM-7");
  await expect(d.locator("meter")).toHaveAttribute("max", "70");
  await msg.fill("a".repeat(64) + "\u200c");
  await expect(d.locator("meter")).toHaveAttribute("max", "67");
  await expect(d.getByText("نیم‌فاصله ZWNJ")).toBeVisible();
  await msg.fill("سلام ");
  await button(page, "+ لینک کوتاه").click();
  await expect(d.locator("article")).toContainText(
    "https://go.example.test/aB3x9K",
  );
  await expect(d.locator("article")).toContainText("لغو11");
  const dest = d.locator('input[type="url"]'),
    token = d.getByLabel(/شناسه ناشناس/);
  await dest.fill("https://shop.example.test.invalid");
  await expect(token).toBeDisabled();
  await dest.fill("https://shop.example.test/path");
  await token.check();
  await d.locator('[name="budget"]').fill("50000");
  const req = page.waitForRequest(
    (r) => r.method() === "POST" && r.url().endsWith("/campaigns"),
  );
  await button(page, "ثبت پیش‌نویس").click();
  expect((await req).postDataJSON()).toMatchObject({
    line_id: uid(20),
    business_id: uid(1),
    short_domain_id: uid(2),
    attach_opaque_click_token: true,
  });
});
test("INV-002 and INV-005 image review, correction and explicit commit", async ({
  app,
  page,
}) => {
  await app.open("/ocr");
  await button(page, "دسته جدید").click();
  await page.locator("dialog select").selectOption(uid(30));
  await page
    .locator('input[type="file"]')
    .setInputFiles({ name: "pixel.png", mimeType: "image/png", buffer: pixel });
  await button(page, "بارگذاری").click();
  await expect(page.getByAltText("تصویر مبدأ")).toBeVisible();
  await expect(page.locator("tr.warm")).toHaveAttribute("title", /0.84/);
  await expect(page.locator(".invalid")).toHaveText("شماره نامعتبر");
  await expect(button(page, "ثبت دسته")).toBeDisabled();
  await button(page, "اصلاح").click();
  await page.getByLabel("phone_e164").fill(phone);
  await button(page, "ذخیره").click();
  await expect(page.getByRole("cell", { name: phone })).toBeVisible();
  await button(page, "تأیید").click();
  await button(page, "ثبت دسته").click();
  await expect(page.getByRole("dialog")).toBeVisible();
  expect(app.state.commits).toBe(0);
  const commit = page.waitForRequest((r) => r.url().endsWith("/commit"));
  await button(page, "تأیید نهایی").click();
  const r = await commit;
  expect(r.headers()["idempotency-key"]).toBeTruthy();
  expect(r.headers()["if-match"]).toBe('"v3"');
  expect(r.postDataJSON()).toEqual({
    review_revision: 3,
    merge_policy: "SKIP_EXISTING",
  });
  await expect(page.getByText("ثبت شد", { exact: true })).toBeVisible();
  expect(app.state.commits).toBe(1);
});
test("OTP ETag conflict and one-time key", async ({ app, page }) => {
  await app.open("/otp");
  await button(page, "portal").click();
  for (const v of [1, 2]) {
    const patch = page.waitForRequest((r) => r.method() === "PATCH");
    await button(page, "ذخیره برنامه").click();
    expect((await patch).headers()["if-match"]).toBe('"v' + v + '"');
    if (v === 1) {
      await button(page, "بارگذاری نسخه جدید").click();
      await expect(page.getByLabel("در ثانیه")).toHaveValue("8");
    }
  }
  await button(page, "برنامه جدید").click();
  await page.getByLabel("شناسه برنامه").fill("demo");
  await button(page, "ذخیره برنامه").click();
  await expect(page.getByLabel("X-API-Key")).toHaveValue(secret);
  await button(page, "بستن").click();
  await expect(page.getByLabel("X-API-Key")).toHaveCount(0);
  expect(
    await page.evaluate(
      (s) => JSON.stringify([localStorage, sessionStorage]).includes(s),
      secret,
    ),
  ).toBe(false);
});
test("OTP service line and Persian ERR-OTP-003", async ({ app, page }) => {
  await app.open("/otp");
  await button(page, "پترن‌ها").click();
  await button(page, "پترن جدید").click();
  await page.getByLabel("کلید قالب").fill("login");
  await page.locator('select[name="line"]').selectOption(uid(21));
  await expect(page.locator('option[value="' + uid(20) + '"]')).toHaveCount(0);
  await page.getByLabel("شناسه پترن تأییدشده").fill("demo");
  await page.getByLabel("متن قالب").fill("رمز {{token}}");
  await button(page, "ثبت پترن").click();
  await expect(page.getByRole("alert")).toContainText("خط خدماتی");
  await expect(page.getByRole("alert")).toContainText("ERR-OTP-003");
});

test("masked admin history, no client credentials", async ({ app, page }) => {
  await app.open("/otp");
  await button(page, "ارسال‌ها").click();
  await expect(page.getByText("+989***0000")).toHaveCSS("direction", "ltr");
  await expect(page.locator("body")).not.toContainText(phone);
  await expect(page.getByLabel("X-API-Key")).toHaveCount(0);
  const filtered = page.waitForRequest((r) =>
    r.url().includes("/otp/dispatches?status=FAILED"),
  );
  await page.getByLabel("وضعیت ارسال").selectOption("FAILED");
  await filtered;
});
