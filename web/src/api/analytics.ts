import { api, query, type Page, type Provider } from "./client";
import type { Counts } from "../lib/analyticsFormat";
export type Summary = Counts & {
  as_of: string;
  delivered_count: number | null;
  human_ctr_pct: number | null;
  cost_per_human_click_irr: number | null;
  click_capture_partial: boolean;
  dlr_reconciliation_pending_count: number | null;
};
export type Group = Counts & { group_key: string; group_label: string };
type Breakdown = Page<Group> & {
  as_of: string;
  time_to_first_click_histogram: {
    from_sec: number;
    to_sec: number | null;
    count: number;
  }[];
  histogram_missing_count: number;
};
export type Account = Provider & {
  account_key: string;
  wallet_balance_irr: number | null;
  wallet_observed_at: string | null;
  low_balance_threshold_irr: number;
};
export type Cost = {
  daily?: { day: string; parts: number; cost_irr: number }[];
  gsm7_parts?: number;
  ucs2_parts?: number;
  gsm7_cost_irr?: number;
  ucs2_cost_irr?: number;
  total_parts: number | null;
  estimated_cost_irr: number | null;
  reconciled_billed_cost_irr: number | null;
  net_billed_cost_irr: number | null;
  refunded_cost_irr: number | null;
  ledger_entry_count: number;
};
export const reports = (id: string) =>
  "/campaigns/" + encodeURIComponent(id) + "/analytics/";
export async function breakdown(
  id: string,
  group_by: string,
  signal?: AbortSignal,
) {
  let cursor: string | undefined;
  let first: Breakdown | undefined;
  const data: Group[] = [];
  const seen = new Set<string>();
  do {
    signal?.throwIfAborted();
    const page: Breakdown = await api(
      reports(id) + "breakdown" + query({ group_by, limit: "100", cursor }),
    );
    first ??= page;
    data.push(...(page.data ?? []));
    cursor = page.meta.next_cursor ?? undefined;
    if (cursor && seen.has(cursor)) throw Error("Invalid cursor");
    if (cursor) seen.add(cursor);
  } while (cursor);
  // Each page repeats the same campaign-wide histogram.
  const total = data.some((r) => r.verified_human_clicks == null)
    ? null
    : data.reduce((n, r) => n + Number(r.verified_human_clicks), 0);
  data.sort(
    (a, b) =>
      (b.verified_human_clicks ?? -1) - (a.verified_human_clicks ?? -1) ||
      a.group_label.localeCompare(b.group_label, "fa"),
  );
  return {
    data,
    total,
    histogram: first.time_to_first_click_histogram ?? [],
    missing: first.histogram_missing_count,
    asOf: first.as_of,
  };
}
export async function costReport(
  days: number,
  otp: boolean,
  now = Date.now(),
  business_id?: string,
) {
  const from = new Date(now - days * 86400000).toISOString(),
    to = new Date(now).toISOString();
  const get = (traffic_type?: string) =>
    api<Cost>(
      "/reports/costs" + query({ from, to, traffic_type, business_id }),
    );
  const [campaign, service, total] = await Promise.all([
    get("CAMPAIGN"),
    otp ? get("OTP") : null,
    otp ? get() : null,
  ]);
  return { campaign, service, total: otp ? total : campaign, from, to };
}
