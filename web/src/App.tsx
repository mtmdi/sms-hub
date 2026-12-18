import { Navigate, NavLink, Route, Routes } from "react-router-dom";

interface ModuleRoute {
  path: string;
  label: string;
  apiScope: string;
  emptyHint: string;
}

const MODULE_ROUTES: ModuleRoute[] = [
  {
    path: "/contacts",
    label: "مخاطبان و سگمنت",
    apiScope: "/api/v1/contacts",
    emptyHint: "فهرست مخاطبان و فیلترهای سگمنتیشن در فاز ۲ پیاده‌سازی می‌شوند.",
  },
  {
    path: "/campaigns",
    label: "کمپین‌ها",
    apiScope: "/api/v1/campaigns",
    emptyHint: "پیش‌نمایش هزینهٔ رئال و اسنپ‌شات ارسال انبوه در فاز ۳ فعال می‌شود.",
  },
  {
    path: "/otp",
    label: "درگاه OTP",
    apiScope: "/api/v1/otp/send",
    emptyHint: "وضعیت مسیرهای خدماتی Primary/Secondary در فاز ۴ نمایش داده می‌شود.",
  },
  {
    path: "/ocr",
    label: "ورود با OCR",
    apiScope: "/api/v1/ocr/batches",
    emptyHint: "صف بررسی انسانی پیش‌ثبت OCR با شبکهٔ ایزوله در فاز ۶ متصل می‌شود.",
  },
  {
    path: "/analytics",
    label: "تحلیل کلیک و هزینه",
    apiScope: "/api/v1/analytics/overview",
    emptyHint: "شاخص‌های تحویل، نرخ کلیک انسانی و دفتر هزینه در فاز ۵ نمایش داده می‌شوند.",
  },
];

function ModulePlaceholder({ module }: { module: ModuleRoute }) {
  return (
    <section className="rounded-lg border border-subtle bg-surface p-6">
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-subtle pb-4">
        <h2 className="text-lg font-semibold text-ink">{module.label}</h2>
        <span className="ltr-token tabular-nums rounded border border-subtle bg-canvas px-2.5 py-1 text-xs text-muted">
          {module.apiScope}
        </span>
      </header>
      <p className="mt-4 text-sm leading-7 text-muted">{module.emptyHint}</p>
    </section>
  );
}

export function AppShell() {
  return (
    <div className="min-h-screen bg-canvas text-ink">
      <header className="border-b border-subtle bg-surface">
        <div className="mx-auto flex max-w-7xl items-center justify-between px-4 py-3 sm:px-6">
          <div className="flex items-center gap-3">
            <span className="h-2.5 w-2.5 rounded-full bg-accent" aria-hidden="true" />
            <h1 className="text-base font-semibold">پلتفرم پیامک سازمانی و درگاه OTP</h1>
          </div>
          <span className="ltr-token tabular-nums text-xs text-muted">Phase 1B Shell · RTL</span>
        </div>
      </header>

      <div className="mx-auto grid max-w-7xl grid-cols-1 gap-6 px-4 py-6 sm:px-6 lg:grid-cols-12">
        <nav aria-label="ماژول‌های سامانه" className="lg:col-span-3">
          <ul className="space-y-1 rounded-lg border border-subtle bg-surface p-2">
            {MODULE_ROUTES.map((item) => (
              <li key={item.path}>
                <NavLink
                  to={item.path}
                  className={({ isActive }) =>
                    `block rounded-md px-3 py-2 text-sm transition-colors ${
                      isActive
                        ? "bg-canvas font-medium text-accent"
                        : "text-muted hover:bg-canvas hover:text-ink"
                    }`
                  }
                >
                  {item.label}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>

        <main className="lg:col-span-9">
          <Routes>
            <Route path="/" element={<Navigate to="/contacts" replace />} />
            {MODULE_ROUTES.map((item) => (
              <Route key={item.path} path={item.path} element={<ModulePlaceholder module={item} />} />
            ))}
          </Routes>
        </main>
      </div>
    </div>
  );
}

export default AppShell;
