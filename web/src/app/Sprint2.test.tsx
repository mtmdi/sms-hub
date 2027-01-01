import { it, expect, vi, beforeEach, afterEach } from "vitest";
import {
  cleanup,
  screen,
  render,
  fireEvent,
  waitFor,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { ApiError, lines, api } from "../api/client";
import {
  promotional,
  tokenAllowed,
  schedule,
} from "../features/campaigns/Campaigns";
import { Review, totals, type Row } from "../features/ocr/Ocr";
import { masked, Otp, AppEditor } from "../features/otp/Otp";
const mock = vi.fn<(path: string, init: RequestInit) => Promise<Response>>();
beforeEach(() => {
  vi.stubGlobal("fetch", mock);
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
});
afterEach(() => {
  cleanup();
  mock.mockReset();
  vi.unstubAllGlobals();
});
function mount(node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  render(<QueryClientProvider client={client}>{node}</QueryClientProvider>);
}
const click = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));
const domain = {
  hostname: "a.example",
  domain_id: "d",
  status: "ACTIVE",
  domain_role: "FIRST_PARTY_DESTINATION",
};
it.each([
  "https://a.example.evil.test",
  "https://a.example@evil.test",
  "http://a.example",
  "https://a.example:80",
  "javascript:void(0)",
  "",
])("refuses token on %s", (url) =>
  expect(tokenAllowed(url, [domain])).toBe(false),
);
it("requires active first party destination in selected business", () => {
  const url = "https://A.example/path";
  expect(tokenAllowed(url, [domain])).toBe(true);
  for (const list of [
    [],
    [{ ...domain, status: "SUSPENDED" }],
    [{ ...domain, domain_role: "SHORT_LINK" }],
  ])
    expect(tokenAllowed(url, list)).toBe(false);
});
it("isolates service and authorized promotional lines", () => {
  const providers = ["PROMOTIONAL", "SERVICE_PATTERN"].map((kind, i) => ({
    provider_id: "p",
    provider_code: "p",
    account_line_type: kind,
    is_active: true,
    sender_lines: [
      {
        line_type: kind,
        line_id: String(i),
        line_number: "n",
        is_active: true,
      },
    ],
  }));
  expect(lines(providers, "SERVICE_PATTERN").map((l) => l.line_id)).toEqual([
    "1",
  ]);
  expect(
    promotional(providers, {
      domains: [],
      sender_lines: [{ sender_line_id: "0" }, { sender_line_id: "1" }],
    }).map((l) => l.line_id),
  ).toEqual(["0"]);
  expect(promotional(providers)).toEqual([]);
});
it("uses Tehran time and rejects invalid dates", () => {
  expect(schedule("1403/01/01", "08:00")).toBe("2024-03-20T04:30:00.000Z");
  expect(schedule("1403/13/01", "08:00")).toBeUndefined();
});
const row: Row = {
  staged_contact_id: "r",
  source_image_id: "i",
  source_row_index: 0,
  normalized: {},
  raw_extracted_payload: {},
  field_confidence: { phone_e164: 0.84 },
  row_classification: "NEW",
  approval_decision: "APPROVED",
  validation_errors: [],
};
function review(r: Row) {
  mock.mockImplementation(async (p) =>
    p.endsWith("images/i")
      ? new Response(null, { status: 410 })
      : Response.json({ data: [r], meta: { next_cursor: null } }),
  );
  mount(
    <Review
      batch={{
        batch_id: "b",
        source_image_count: 1,
        staged_row_count: 1,
        status: "READY_FOR_REVIEW",
        review_revision: 3,
      }}
      etag='"3"'
      refresh={async () => {}}
    />,
  );
}
it("keeps multipart boundary browser-owned", async () => {
  mock.mockResolvedValue(Response.json({}));
  const body = new FormData();
  await api("/ocr/batches", "POST", body);
  const init = mock.mock.calls[0][1];
  expect(init.body).toBe(body);
  expect(init.headers).not.toHaveProperty("Content-Type");
  expect(init.headers).toHaveProperty("Idempotency-Key");
});
it("flags low scores and requires explicit confirmation before commit", async () => {
  review(row);
  expect((await screen.findByTitle("phone_e164 0.84")).className).toBe("warm");
  click("ثبت دسته");
  expect(mock.mock.calls.some(([p]) => p.endsWith("/commit"))).toBe(false);
  click("تأیید نهایی");
  await waitFor(() =>
    expect(mock).toHaveBeenCalledWith(
      "/api/v1/ocr/batches/b/commit",
      expect.objectContaining({
        method: "POST",
        headers: expect.objectContaining({
          "If-Match": '"3"',
          "Idempotency-Key": expect.any(String),
        }),
        body: JSON.stringify({
          review_revision: 3,
          merge_policy: "SKIP_EXISTING",
        }),
      }),
    ),
  );
});
it("keeps threshold inclusive and blocks invalid phones", async () => {
  review({
    ...row,
    field_confidence: { phone_e164: 0.85 },
    validation_errors: [{ field: "phone_e164", code: "INVALID_PHONE" }],
  });
  expect((await screen.findByTitle("phone_e164 0.85")).className).toBe("");
  expect(
    screen.getByRole("button", { name: "ثبت دسته" }).hasAttribute("disabled"),
  ).toBe(true);
  expect(screen.getByText("شماره نامعتبر").className).toBe("invalid");
});
it("counts skipped records separately from unresolved rows", () => {
  expect(
    totals(
      [
        row,
        { ...row, approval_decision: "REJECTED" },
        { ...row, row_classification: "IN_BATCH_DUPLICATE" },
        { ...row, row_classification: "CONFLICT_UPDATE" },
      ],
      "SKIP_EXISTING",
    ),
  ).toEqual({ fresh: 1, invalid: 1, skip: 1, pending: 1, update: 0 });
});
it("reloads the version on 412 and sends the new ETag on retry", async () => {
  const app = (n: number) =>
    Response.json(
      { app_key: "demo", is_active: true, rps_limit: n },
      { headers: { ETag: '"v' + n + '"' } },
    );
  mock
    .mockResolvedValueOnce(
      Response.json({ items: [], meta: { next_cursor: null } }),
    )
    .mockResolvedValueOnce(app(1))
    .mockResolvedValueOnce(
      Response.json({ error_code: "ERR-SYS-004" }, { status: 412 }),
    )
    .mockResolvedValueOnce(app(2))
    .mockResolvedValueOnce(Response.json({}));
  const done = vi.fn();
  mount(<AppEditor id="app" finish={done} />);
  await screen.findByDisplayValue("demo");
  click("ذخیره برنامه");
  fireEvent.click(await screen.findByText("بارگذاری نسخه جدید"));
  await screen.findByDisplayValue("2");
  click("ذخیره برنامه");
  await waitFor(() => expect(done).toHaveBeenCalledOnce());
  expect(
    mock.mock.calls
      .filter(([, o]) => o.method === "PATCH")
      .map(([, o]) => new Headers(o.headers).get("If-Match")),
  ).toEqual(['"v1"', '"v2"']);
});
it("clears one-time key on dismissal", async () => {
  const write = vi.fn();
  vi.stubGlobal("localStorage", { setItem: write });
  mock
    .mockResolvedValueOnce(Response.json({ items: [] }))
    .mockResolvedValueOnce(
      Response.json({ items: [], meta: { next_cursor: null } }),
    )
    .mockResolvedValueOnce(
      Response.json({ items: [], meta: { next_cursor: null } }),
    )
    .mockResolvedValueOnce(Response.json({ api_key: "one-time-demo" }))
    .mockResolvedValue(Response.json({ items: [] }));
  mount(<Otp />);
  await screen.findByText("موردی پیدا نشد");
  click("برنامه جدید");
  fireEvent.change(screen.getByLabelText("شناسه برنامه"), {
    target: { value: "demo" },
  });
  click("ذخیره برنامه");
  await screen.findByDisplayValue("one-time-demo");
  click("بستن");
  expect(screen.queryByDisplayValue("one-time-demo")).toBeNull();
  expect(write).not.toHaveBeenCalled();
});
it("accepts wire masks only", () => {
  expect(masked("+989******00")).toBe("+989******00");
  expect(masked("+989***0000")).toBe("+989***0000");
  expect(masked("+989" + "0".repeat(9))).toBe("—");
});
it("maps service line errors", () =>
  expect(
    new ApiError({ error_code: "ERR-OTP-003", status: 422 }).message,
  ).toContain("خط خدماتی"));
