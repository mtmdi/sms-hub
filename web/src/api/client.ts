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
export async function api<T>(
  path: string,
  method = "GET",
  body?: unknown,
  etag?: string,
  key = crypto.randomUUID(),
): Promise<T> {
  const headers: Record<string, string> = {
    "X-Request-Id": crypto.randomUUID(),
  };
  const jwt = sessionStorage.getItem(sessionKey);
  if (jwt && path != "/auth/login") headers.Authorization = "Bearer " + jwt;
  if (method === "POST" && path != "/segments/preview")
    headers["Idempotency-Key"] = key;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (etag) headers["If-Match"] = etag;
  const res = await fetch("/api/v1" + path, {
    method,
    headers,
    body: JSON.stringify(body),
    credentials: "same-origin",
    cache: "no-store",
    redirect: "error",
  });
  if (!res.ok) {
    const p = await res.json().catch(() => ({}));
    if (res.status === 401 && jwt && jwt === sessionStorage.getItem(sessionKey))
      window.dispatchEvent(new Event("expired"));
    throw new ApiError({
      ...p,
      status: res.status,
      error_code: p?.error_code ?? "",
    });
  }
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
