import { test, expect, button } from "./fixtures/appFixture";
test("known totals, small rate, null cost, charts and wallet", async ({
  app,
  page,
}) => {
  await app.open("/analytics");
  const report = page.locator(".reports");
  await expect(report.locator(".report-chart svg")).toHaveCount(2);
  for (const chart of await report.locator(".report-chart svg").all())
    await expect(chart.locator('path[fill^="url"]').first()).toBeVisible();
  const metric = (name: string) =>
    report.locator(".metric").filter({ hasText: name });
  await expect(metric("تحویل‌شده")).toContainText("۲۵۰٬۰۰۰");
  await expect(metric("کلیک انسانی تاییدشده")).toContainText("کلیک خام ۲۵۰");
  await expect(metric("کلیک انسانی تاییدشده").locator("strong")).toHaveText(
    "۲۰۰",
  );
  await expect(metric("کلیک‌کننده یکتا")).toContainText("۱۲۵");
  await expect(metric("نرخ کلیک انسانی")).toContainText("<0.1%");
  await expect(metric("هزینه هر کلیک انسانی").locator("strong")).toHaveText(
    "—",
  );
  await expect(report.getByText("ثبت ناقص کلیک")).toHaveClass(/warning/);
  await expect(report.locator(".rank span")).toHaveCSS("height", "3px");
  await button(page, "هزینه و اعتبار").click();
  await expect(report.getByText("کمبود اعتبار")).toHaveClass(/warning/);
  await expect(metric("مجموع بخش‌ها").locator("strong")).toHaveText("۲۰۰");
});
