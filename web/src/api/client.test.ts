import { it, expect, vi, afterEach } from "vitest";
import { api, ApiError, sessionKey, tag } from "./client";
import { permissions } from "../auth/Session";
import { serialize } from "../features/segments/Segments";
import { phone, birth } from "../features/crm/Contacts";
afterEach(() => {
  vi.unstubAllGlobals();
  sessionStorage.clear();
});
it("sends authenticated POST with a unique idempotency key", async () => {
  sessionStorage.setItem(sessionKey, "sample");
  const mock = vi.fn(
    async (_url: string, _opts: RequestInit) => new Response("{}"),
  );
  vi.stubGlobal("fetch", mock);
  await api("/businesses", "POST", {});
  await api("/businesses", "POST", {});
  const headers = mock.mock.calls.map(
    (c) => c[1].headers as Record<string, string>,
  );
  expect(headers[0].Authorization).toBe("Bearer sample");
  expect(headers[0]["Idempotency-Key"]).toMatch(/^[a-f0-9-]{36}$/);
  expect(headers[1]["Idempotency-Key"]).not.toBe(headers[0]["Idempotency-Key"]);
});
it("maps problem details without echoing sensitive text", async () => {
  vi.stubGlobal("fetch", async () =>
    Response.json(
      { detail: "private", trace_id: "trace", error_code: "ERR-BIZ-002" },
      { status: 409 },
    ),
  );
  await expect(api("/businesses")).rejects.toMatchObject({
    problem: { trace_id: "trace", status: 409 },
    message: "این دامنه قبلاً برای بیزینس دیگری ثبت شده است",
  });
});
it.each([
  "AUTH-001",
  "AUTH-002",
  "AUTH-003",
  "AUTH-004",
  "BIZ-001",
  "BIZ-002",
  "BIZ-003",
  "BIZ-004",
  "CRM-001",
  "CRM-002",
  "CRM-003",
  "CRM-004",
  "CRM-005",
  "CRM-006",
  "CRM-007",
])("localizes %s", (code) => {
  expect(
    new ApiError({ error_code: "ERR-" + code, status: 422 }).message,
  ).not.toEqual("درخواست انجام نشد.");
});
it("guards business administration", () => {
  expect(permissions(["ANALYST_VIEWER"]).admin).toBe(false);
  expect(permissions(["PLATFORM_ADMIN"]).admin).toBe(true);
  expect(permissions(["CAMPAIGN_MANAGER"]).contacts).toBe(false);
});
it("normalizes mobile and rejects landline", () => {
  expect(phone("۰۹۰۰‌۰۰۰۰۰۰۰")).toBe("+989000000000");
  expect(phone("02112345678")).toBe("");
});
it("converts Jalali and rejects invalid dates", () => {
  expect(birth("۱۳۷۰/۰۵/۲۱")).toEqual({
    birth_date: "1991-08-12",
    birth_year: 1991,
  });
  expect(birth("1400/13/23")).toBeUndefined();
});
it("generates distinct strong ETags for microsecond changes", async () => {
  const a = await tag("sku", { updated_at: "2026-01-01T00:00:00.000001Z" });
  expect(a).toMatch(/^"[a-f0-9]{32}"$/);
  expect(a).not.toBe(await tag("sku", { updated_at: "2026-01-01T00:00:00Z" }));
});
it("serializes typed range and exclusion to strict wire groups", () => {
  expect(
    serialize({ field: "birth_year", operator: "BETWEEN", value: "1990,2000" }),
  ).toEqual({
    op: "AND",
    children: [
      { field: "birth_year", operator: "GTE", value: 1990 },
      { field: "birth_year", operator: "LTE", value: 2000 },
    ],
  });
  expect(
    serialize({ field: "city_id", operator: "NOT_IN", value: "101،102" }),
  ).toEqual({
    op: "NOT",
    children: [{ field: "city_id", operator: "IN", value: [101, 102] }],
  });
});
it("rejects invalid event windows and oversized groups", () => {
  expect(() =>
    serialize({ predicate: "not_sent_sms_in_last_days", days: 366 }),
  ).toThrow();
  expect(() =>
    serialize({
      op: "OR",
      children: Array(21).fill({
        field: "gender",
        operator: "EQ",
        value: "MALE",
      }),
    }),
  ).toThrow();
});

it("rotates a PKCE session once and retries with the original idempotency key", async () => {
  sessionStorage.setItem(sessionKey, "expired");
  sessionStorage.setItem("hub.refreshable", "a".repeat(43));
  const csrf = "a".repeat(43);
  const cookie = vi
    .spyOn(document, "cookie", "get")
    .mockReturnValue("__Host-admin_csrf=" + csrf);
  const mock = vi.fn(async (path: string, opts: RequestInit) => {
    const h = new Headers(opts.headers);
    if (path.endsWith("/refresh")) {
      expect(h.get("X-CSRF-Token")).toBe(csrf);
      expect(h.has("Authorization")).toBe(false);
      return Response.json({ access_token: "renewed" });
    }
    return h.get("Authorization") === "Bearer renewed"
      ? Response.json({ ok: true })
      : Response.json({}, { status: 401 });
  });
  vi.stubGlobal("fetch", mock);
  try {
    expect(await api("/contacts", "POST", {})).toEqual({ ok: true });
    expect(mock).toHaveBeenCalledTimes(3);
    const key = (i: number) =>
      new Headers(mock.mock.calls[i][1].headers).get("Idempotency-Key");
    expect(key(0)).toBe(key(2));
    expect(key(1)).not.toBe(key(0));
  } finally {
    cookie.mockRestore();
  }
});

it("serializes a tag rule and rejects malformed IDs", () => {
  const tag_id = "01950000-0000-7000-8000-000000000001";
  expect(serialize({ predicate: "has_tag", tag_id })).toEqual({
    predicate: "has_tag",
    tag_id,
  });
  expect(() => serialize({ predicate: "has_tag", tag_id: "bad" })).toThrow();
});
