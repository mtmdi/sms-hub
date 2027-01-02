import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
export type ProblemDetails = {
  status: number;
  error_code: string;
  title?: string;
  detail?: string;
  trace_id?: string;
  errors?: { field: string; reason: string; code: string }[];
};
const messages: Record<string, string> = {
  "ERR-CMP-001": "الگو، خط تبلیغاتی، زمان یا مقصد/UTM قید ورودی را ندارد.",
  "ERR-CMP-002": "کمپین مجاز پیدا نشد.",
  "ERR-CMP-003": "گذار در وضعیت فعلی مجاز نیست یا عملیات پیشین در جریان است.",
  "ERR-CMP-004": "نسخهٔ snapshot با نسخهٔ تصویب‌پذیر برابر نیست.",
  "ERR-CMP-005": "برآورد بیشتر از بودجهٔ کمپین است.",
  "ERR-CMP-006": "ماندهٔ معتبر کافی یا snapshot موجودی تازه در دسترس نیست.",
  "ERR-CMP-007": "ساعات سکوت یا علت توقف هنوز ادامهٔ اجرا را منع می‌کند.",
  "ERR-SMS-001": "نمونه، جای‌نگهدار، طول پیوند یا پسوند نامعتبر است.",
  "ERR-SMS-002": "حساب ارائه‌دهندهٔ مجاز پیدا نشد.",
  "ERR-SMS-003": "بازهٔ تعرفه هم‌پوشان است یا نسخهٔ تاریخی باید حفظ شود.",
  "ERR-SMS-004": "بازهٔ زمانی یا ترکیب فیلتر هزینه ناسازگار است.",
  "ERR-SMS-005": "امضای DLR یا timestamp حساب نامعتبر است.",
  "ERR-SMS-006": "مبدأ یا حساب برای webhook فعال نیست.",
  "ERR-SMS-007": "وضعیت یا مرجع DLR با پروفایل آداپتور منطبق نیست.",
  "ERR-SMS-008": "هویت DLR سابق با معنای متعارض بازپخش شده است.",
  "ERR-OTP-001": "شماره به هویت همراه معتبر تبدیل نشد.",
  "ERR-OTP-002": "tokens یا purpose با پترن و برنامه سازگار نیست.",
  "ERR-OTP-003": "نگاشت پترن یا خط خدماتی معتبر در دسترس یا مجاز نیست.",
  "ERR-OTP-004": "cooldown شماره، سقف یا نرخ برنامه عبور کرده است.",
  "ERR-OTP-005": "رزرو، سهمیه یا ثبت dispatch قطعی نیست.",
  "ERR-OTP-006": "dispatch متعلق به برنامه یا حساب مدیریتی مجاز نیست.",
  "ERR-OTP-007":
    "app_key تکراری، چرخش متعارض یا تنظیم ناسازگار با وضعیت فعال است.",
  "ERR-OTP-008": "نگاشت نسخهٔ پترن برای حساب و خط قبلاً ثبت شده است.",
  "ERR-OCR-001": "هندسه، نگاشت یا نسخهٔ قالب نامعتبر است.",
  "ERR-OCR-002": "قالب مجاز یا نسخهٔ فعال پیدا نشد.",
  "ERR-OCR-003": "اندازهٔ فایل یا مجموع multipart فراتر از حد است.",
  "ERR-OCR-004": "ردیف، دسته یا تصویر در قلمرو مجاز پیدا نشد.",
  "ERR-OCR-005": "نسخهٔ تصویر طبق سیاست نگهداری پاک شده است.",
  "ERR-OCR-006": "وضعیت برای بازبینی/ثبت مناسب نیست یا revision منقضی شده است.",
  "ERR-OCR-007":
    "ردیف مشمول INVALID، خطای مسدودکننده یا سیاست/تصمیم نامعتبر است.",
  "ERR-LNK-001": "پیوند فعال پیدا نشد.",
  "ERR-LNK-002": "اعتبار پیوند پایان یافته است.",
  "ERR-LNK-003": "سرویس پیوند در دسترس نیست.",
  "ERR-LNK-004": "این دسته‌بندی برای گزارش مجاز نیست.",
  "ERR-SYS-001": "درخواست یا نشانگر صفحه معتبر نیست.",
  "ERR-SYS-008": "سقف درخواست پر شده است. کمی بعد دوباره تلاش کنید.",
  "ERR-SYS-010": "سرویس گزارش در دسترس نیست.",
  "ERR-AUTH-001": "نشست معتبر نیست. دوباره وارد شوید.",
  "ERR-AUTH-002": "دسترسی کافی ندارید.",
  "ERR-AUTH-003": "کد ورود معتبر نیست.",
  "ERR-AUTH-004": "نشست منقضی شده است.",
  "ERR-BIZ-001": "کسب‌وکار پیدا نشد.",
  "ERR-BIZ-002": "این دامنه قبلاً برای بیزینس دیگری ثبت شده است",
  "ERR-BIZ-003": "دامنه یا تنظیمات آن معتبر نیست.",
  "ERR-BIZ-004": "خط ارسال مجاز نیست.",
  "ERR-CRM-001": "کلید ویژگی تکراری است.",
  "ERR-CRM-002": "ویژگی پیدا نشد.",
  "ERR-CRM-003": "اطلاعات با تعریف ویژگی یا مشخصات مخاطب سازگار نیست.",
  "ERR-CRM-004": "این شماره قبلاً ثبت شده است.",
  "ERR-CRM-005": "مخاطب پیدا نشد.",
  "ERR-CRM-006": "شرط‌های گروه معتبر نیست.",
  "ERR-CRM-007": "گروه پیدا نشد.",
  "ERR-SYS-004": "اطلاعات تغییر کرده است. دوباره بارگیری کنید.",
  "ERR-SYS-006": "ورودی‌ها را بررسی کنید.",
};
export class ApiError extends Error {
  constructor(public problem: ProblemDetails) {
    super(
      messages[problem.error_code] ??
        (problem.status === 404
          ? "این سرویس در دسترس نیست."
          : "درخواست انجام نشد."),
    );
  }
}
export const sessionKey = "hub.jwt";
// Only cookie-bound sessions may refresh. Never replace a manually supplied bearer
// with credentials from a previous browser session.
export const refreshKey = "hub.refreshable";
export function csrfCookie() {
  return document.cookie.match(/(?:^|; *)__Host-admin_csrf=([^;]+)/)?.[1];
}
export function bindRefresh(enabled: boolean) {
  const csrf = enabled && csrfCookie();
  if (csrf) sessionStorage.setItem(refreshKey, csrf);
  else sessionStorage.removeItem(refreshKey);
}
let pending: Promise<string> | undefined;
function refresh(jwt: string, csrf: string) {
  pending ??= fetch("/api/v1/auth/refresh", {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    redirect: "error",
    headers: {
      "X-CSRF-Token": csrf,
      "Idempotency-Key": crypto.randomUUID(),
      "X-Request-Id": crypto.randomUUID(),
    },
  })
    .then(async (response) => {
      const token = response.ok && (await response.json()).access_token;
      if (
        typeof token !== "string" ||
        !token ||
        sessionStorage.getItem(sessionKey) !== jwt
      )
        throw new Error("Session expired");
      bindRefresh(true);
      sessionStorage.setItem(sessionKey, token);
      return token;
    })
    .finally(() => {
      pending = undefined;
    });
  return pending;
}

export async function api<T>(
  path: string,
  method = "GET",
  body?: unknown,
  etag?: string,
  key = crypto.randomUUID(),
  onTag?: (t: string) => void,
  retried = false,
): Promise<T> {
  const headers: Record<string, string> = {
    "X-Request-Id": crypto.randomUUID(),
  };
  const jwt = sessionStorage.getItem(sessionKey);
  if (jwt && path != "/auth/login") headers.Authorization = "Bearer " + jwt;
  if (
    (method === "POST" && path != "/segments/preview") ||
    path.endsWith("/cancel")
  )
    headers["Idempotency-Key"] = key;
  if (body !== undefined && !(body instanceof FormData))
    headers["Content-Type"] = "application/json";
  if (etag) headers["If-Match"] = etag;
  const res = await fetch("/api/v1" + path, {
    method,
    headers,
    body: body instanceof FormData ? body : JSON.stringify(body),
    credentials: "same-origin",
    cache: "no-store",
    redirect: "error",
  });
  if (!res.ok) {
    if (
      res.status === 401 &&
      jwt &&
      !retried &&
      path !== "/auth/login" &&
      path !== "/auth/change-password" &&
      sessionStorage.getItem(refreshKey)
    ) {
      const csrf = csrfCookie();
      if (
        csrf &&
        csrf === sessionStorage.getItem(refreshKey) &&
        sessionStorage.getItem(sessionKey) === jwt
      ) {
        const renewed = await refresh(jwt, csrf).catch(() => null);
        if (renewed) return api<T>(path, method, body, etag, key, onTag, true);
      }
    }
    const p = await res.json().catch(() => ({}));
    if (
      path !== "/auth/change-password" &&
      res.status === 401 &&
      jwt &&
      jwt === sessionStorage.getItem(sessionKey)
    )
      window.dispatchEvent(new Event("expired"));
    throw new ApiError({
      ...p,
      status: res.status,
      error_code: p?.error_code ?? "",
    });
  }
  onTag?.(res.headers.get("ETag") ?? "");
  return res.status === 204 ? (undefined as T) : res.json();
}
export type Page<T> = {
  data: T[];
  meta: { next_cursor: string | null; has_more: boolean };
};
export function query(params: Record<string, string | undefined>) {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) p.set(k, v);
  return p.size ? "?" + p : "";
}
export async function all<T>(
  path: string,
  params: Record<string, string> = {},
) {
  const rows: T[] = [];
  let cursor = "";
  do {
    const page: Page<T> & { items?: T[] } = await api(
      path + query({ ...params, limit: "100", cursor }),
    );
    rows.push(...(page.items ?? page.data ?? []));
    cursor = page.meta.next_cursor ?? "";
  } while (cursor);
  return rows;
}
export function useRows<T>(
  path: string,
  params: Record<string, string> = {},
  enabled = true,
) {
  return useQuery({
    queryKey: [path, params],
    queryFn: () => all<T>(path, params),
    enabled,
  });
}
export function useWrite(done?: () => void) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({
      path,
      method,
      body,
      etag,
      key,
    }: {
      path: string;
      method: string;
      body?: unknown;
      etag?: string;
      key?: ReturnType<typeof crypto.randomUUID>;
    }) => api(path, method, body, etag, key),
    onSuccess: () => {
      done?.();
      return client.invalidateQueries();
    },
  });
}
export type Version = { updated_at: string; row_version?: number };
export async function tag(id: string, row: Version) {
  const [sec, fraction = ""] = row.updated_at.replace(/Z$/, "").split(".");
  const ns =
    BigInt(Date.parse(sec + "Z")) * 1000000n + BigInt(fraction.padEnd(9, "0"));
  const bytes = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode([id, row.row_version ?? 0, ns].join(":")),
  );
  return (
    '"' +
    Array.from(new Uint8Array(bytes).slice(0, 16), (b) =>
      b.toString(16).padStart(2, "0"),
    ).join("") +
    '"'
  );
}

export async function versioned<T>(path: string) {
  let etag = "";
  const data = await api<T>(
    path,
    "GET",
    undefined,
    undefined,
    undefined,
    (t) => (etag = t),
  );
  return { data, etag };
}
export type Provider = {
  provider_id: string;
  provider_code: string;
  is_active: boolean;
  account_line_type: string;
  sender_lines: {
    line_id: string;
    line_type: string;
    line_number: string;
    is_active: boolean;
  }[];
};
export function lines(providers: Provider[], kind: string) {
  return providers
    .filter((p) => p.is_active && p.account_line_type === kind)
    .flatMap((p) =>
      (p.sender_lines ?? [])
        .filter((l) => l.line_type === kind && l.is_active)
        .map((l) => ({
          ...l,
          provider_id: p.provider_id,
          provider_code: p.provider_code,
        })),
    );
}
