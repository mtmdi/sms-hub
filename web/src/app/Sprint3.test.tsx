import { it, expect, vi, beforeEach, afterEach } from "vitest";
import {
  cleanup,
  render,
  screen,
  fireEvent,
  waitFor,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { Business } from "./Shell";
import Analytics, { Overview, Wallet } from "../features/analytics/Analytics";
import { EChart } from "../components/EChart";
import { breakdown, costReport, type Summary } from "../api/analytics";
import { ApiError, sessionKey } from "../api/client";

const chart = vi.hoisted(() => ({
  resize: vi.fn(),
  dispose: vi.fn(),
  setOption: vi.fn(),
}));
vi.mock("echarts/core", () => ({ use: vi.fn(), init: () => chart }));
vi.mock("echarts/charts", () => ({ BarChart: {} }));
vi.mock("echarts/components", () => ({
  GridComponent: {},
  TooltipComponent: {},
}));
vi.mock("echarts/renderers", () => ({ SVGRenderer: {} }));
vi.mock("../auth/Session", () => ({
  useSession: () => ({ admin: false, user: { roles: ["ANALYST"] } }),
}));
const mock = vi.fn<(path: string) => Promise<Response>>();
beforeEach(() => vi.stubGlobal("fetch", mock));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.clearAllMocks();
  mock.mockReset();
  sessionStorage.clear();
  document.documentElement.classList.remove("dark");
});
const summary: Summary = {
  as_of: "2026-01-01T00:00:00Z",
  delivered_count: 1000,
  raw_clicks: 250,
  verified_human_clicks: 200,
  unique_human_clickers: 125,
  human_ctr_pct: 12.5,
  cost_per_human_click_irr: null,
  click_capture_partial: false,
  dlr_reconciliation_pending_count: 0,
};
const account = {
  provider_code: "Demo",
  provider_id: "provider",
  account_key: "account",
  account_line_type: "SERVICE_PATTERN",
  is_active: true,
  sender_lines: [],
  wallet_observed_at: new Date().toISOString(),
  low_balance_threshold_irr: 1000,
  wallet_balance_irr: 800,
};
const page = (data: unknown[], next: string | null = null) => ({
  data,
  meta: { has_more: !!next, next_cursor: next },
});
const histogram = [{ from_sec: 0, to_sec: 60, count: 125 }];
function group(label: string, n: number) {
  return {
    group_key: label,
    group_label: label,
    verified_human_clicks: n,
    raw_clicks: n,
    unique_human_clickers: n,
  };
}
function mount() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <Business.Provider value="brand">
          <Analytics />
        </Business.Provider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
it("shows exact known totals, null cost and only applicable warnings", () => {
  const { rerender } = render(<Overview data={summary} />);
  expect(screen.getByText("۱۲٫۵٪")).toBeTruthy();
  expect(screen.getByText("۲۰٪")).toBeTruthy();
  expect(screen.getByText("—")).toBeTruthy();
  expect(screen.queryByText("ثبت ناقص کلیک")).toBeNull();
  rerender(
    <Overview
      data={{
        ...summary,
        click_capture_partial: true,
        dlr_reconciliation_pending_count: 8,
        delivered_count: 4,
        human_ctr_pct: 25,
      }}
    />,
  );
  expect(screen.getByText("ثبت ناقص کلیک").classList.contains("warning")).toBe(
    true,
  );
  expect(screen.getByText(/در انتظار تحویل ۸/)).toBeTruthy();
  expect(screen.getByText("۲۵٪").closest("strong")?.className).toBe("neutral");
});
it("flags low wallets without treating an unknown balance as zero", () => {
  const { rerender } = render(<Wallet account={account} />);
  expect(screen.getByText("کمبود اعتبار")).toBeTruthy();
  expect(screen.getByText("۸۰۰ ریال").className).toBe("wallet-alert");
  rerender(
    <Wallet
      account={{
        ...account,
        wallet_balance_irr: null,
        wallet_observed_at: null,
      }}
    />,
  );
  expect(screen.queryByText("کمبود اعتبار")).toBeNull();
  expect(screen.getByText("—")).toBeTruthy();
  expect(screen.getByText(/نیازمند بررسی/)).toBeTruthy();
});
it("ranks all pages once without doubling histogram counts", async () => {
  mock
    .mockResolvedValueOnce(
      Response.json({
        ...page([group("a", 20)], "next+key"),
        time_to_first_click_histogram: histogram,
      }),
    )
    .mockResolvedValueOnce(
      Response.json({
        ...page([group("b", 80)]),
        time_to_first_click_histogram: histogram,
      }),
    );
  const result = await breakdown("c", "province");
  expect(result.data.map((r) => r.group_key)).toEqual(["b", "a"]);
  expect(result.total).toBe(100);
  expect(result.histogram).toEqual(histogram);
  expect(mock.mock.calls[1][0]).toContain("cursor=next%2Bkey");
});
it("scopes campaigns, uses Go keys and filters sensitive labels without logging", async () => {
  const logs = [
    vi.spyOn(console, "log"),
    vi.spyOn(console, "error"),
    vi.spyOn(console, "warn"),
  ];
  sessionStorage.setItem(sessionKey, "test-secret");
  mock.mockImplementation(async (p) =>
    Response.json(
      p.includes("breakdown")
        ? {
            ...page([group("تهران", 150), group("private@example.test", 50)]),
            time_to_first_click_histogram: histogram,
            histogram_missing_count: 0,
          }
        : p.endsWith("/summary")
          ? summary
          : page([
              { campaign_id: "c", business_id: "brand", name: "نمونه" },
              { campaign_id: "other", business_id: "else", name: "دیگر" },
            ]),
    ),
  );
  const { container } = mount();
  await screen.findByText("تهران");
  expect(screen.queryByText("دیگر")).toBeNull();
  expect(screen.queryByText("private@example.test")).toBeNull();
  expect(container.querySelector<HTMLElement>(".rank span")?.style.width).toBe(
    "75%",
  );
  expect(
    screen
      .getByRole("img", { name: /زمان اولین کلیک/ })
      .getAttribute("aria-label"),
  ).toContain("۱۲۵");
  fireEvent.click(screen.getByText("دستگاه"));
  await waitFor(() =>
    expect(
      mock.mock.calls.some(([p]) =>
        p.includes("/campaigns/c/analytics/breakdown?group_by=device_family"),
      ),
    ).toBe(true),
  );
  for (const log of logs) expect(log.mock.calls).toEqual([]);
});
it("shows loading, Persian problems, retry and empty navigation", async () => {
  mock
    .mockResolvedValueOnce(
      Response.json({ error_code: "ERR-LNK-004" }, { status: 422 }),
    )
    .mockResolvedValueOnce(Response.json(page([])));
  mount();
  expect(screen.getByLabelText("بارگیری")).toBeTruthy();
  expect((await screen.findByRole("alert")).textContent).toContain("دسته‌بندی");
  fireEvent.click(screen.getByText("تلاش دوباره"));
  expect((await screen.findByRole("link")).getAttribute("href")).toBe(
    "/campaigns",
  );
});
it("keeps campaign-only readers out of OTP reports", async () => {
  mock.mockResolvedValue(Response.json({ ledger_entry_count: 0 }));
  await costReport(7, false);
  expect(mock).toHaveBeenCalledTimes(1);
  expect(mock.mock.calls[0][0]).toContain("traffic_type=CAMPAIGN");
});
it("uses identical time windows across both traffic types and total", async () => {
  mock.mockImplementation(async () => Response.json({ ledger_entry_count: 1 }));
  await costReport(30, true);
  const params = mock.mock.calls.map(
    ([p]) => new URL(p, "https://test.invalid").searchParams,
  );
  expect(params.map((p) => p.get("traffic_type"))).toEqual([
    "CAMPAIGN",
    "OTP",
    null,
  ]);
  expect(
    new Set(params.map((p) => p.get("from") + ":" + p.get("to"))).size,
  ).toBe(1);
  expect(
    Date.parse(params[0].get("to")!) - Date.parse(params[0].get("from")!),
  ).toBe(30 * 86400000);
});
it("renders wallet and reconciled cost from the mounted endpoints", async () => {
  mock.mockImplementation(async (p) =>
    Response.json(
      p.includes("providers")
        ? page([account])
        : p.includes("reports/costs")
          ? {
              daily: [{ day: "2026-10-01", cost_irr: 1600, parts: 15 }],
              gsm7_parts: 5,
              ucs2_parts: 10,
              gsm7_cost_irr: 600,
              ucs2_cost_irr: 1000,
              ledger_entry_count: 1,
              reconciled_billed_cost_irr: 1680,
              net_billed_cost_irr: 1600,
              total_parts: 15,
            }
          : page([]),
    ),
  );
  mount();
  fireEvent.click(screen.getByText("هزینه و اعتبار"));
  await screen.findByText("۱٬۶۸۰ ریال");
  expect(screen.getByText("کمبود اعتبار")).toBeTruthy();
  expect(screen.getByText("GSM-7")).toBeTruthy();
  expect(screen.getByText("UCS-2")).toBeTruthy();
  expect(screen.getByText("هزینه روزانه به ریال")).toBeTruthy();
  fireEvent.click(screen.getByText("۹۰ روز"));
  await waitFor(() =>
    expect(
      mock.mock.calls.filter(([p]) => p.includes("reports/costs")).length,
    ).toBe(6),
  );
});
it.each(["001", "002", "003", "004"])("localizes ERR-LNK-%s", (code) => {
  expect(
    new ApiError({ error_code: "ERR-LNK-" + code, status: 422 }).message,
  ).not.toBe("درخواست انجام نشد.");
});
it("resizes, reacts to theme and disconnects before disposal", async () => {
  let resize = () => {};
  const disconnect = vi.fn();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(cb: () => void) {
        resize = cb;
      }
      observe() {}
      disconnect = disconnect;
    },
  );
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(500);
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(250);
  const { unmount } = render(<EChart title="کلیک" items={[["انسانی", 5]]} />);
  expect(chart.resize).toHaveBeenCalledOnce();
  resize();
  expect(chart.resize).toHaveBeenCalledTimes(2);
  document.documentElement.classList.add("dark");
  await waitFor(() => expect(chart.resize).toHaveBeenCalledTimes(3));
  unmount();
  expect(disconnect).toHaveBeenCalledOnce();
  expect(chart.dispose).toHaveBeenCalledOnce();
});
