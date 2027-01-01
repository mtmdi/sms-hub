type Numeric = number | null | undefined;
const count = new Intl.NumberFormat("fa-IR", { maximumFractionDigits: 2 });
export const dash = "—";
export const formatNullableCount = (n: Numeric) =>
  n != null && Number.isFinite(n) ? count.format(n) : dash;
export const formatIRR = (n: Numeric) =>
  formatNullableCount(n) === dash ? dash : formatNullableCount(n) + " ریال";
export function formatPercent(pct: Numeric, denominator: Numeric = 1) {
  if (
    pct == null ||
    !Number.isFinite(pct) ||
    denominator == null ||
    denominator <= 0
  )
    return dash;
  return pct > 0 && pct < 0.1 ? "<0.1%" : count.format(pct) + "٪";
}
export const isTinyBase = (n: Numeric) => n != null && n < 5;
export const ratio = (value: Numeric, base: Numeric) =>
  value == null || !base ? null : (value / base) * 100;
export type Counts = {
  raw_clicks: number | null;
  verified_human_clicks: number | null;
  unique_human_clickers: number | null;
};
export function funnel(c: Counts) {
  const {
    raw_clicks: r,
    verified_human_clicks: h,
    unique_human_clickers: u,
  } = c;
  const invalid =
    (r != null && h != null && h > r) ||
    (h != null && u != null && u > h) ||
    [r, h, u].some((v) => v != null && v < 0);
  const bots = invalid || r == null || h == null ? null : r - h;
  return { invalid, bots, share: ratio(bots, r) };
}
export function wallet(
  balance: Numeric,
  threshold: Numeric,
  at: string | null,
  now = Date.now(),
) {
  return {
    low: balance != null && threshold != null && balance < threshold,
    stale:
      !at ||
      !Number.isFinite(Date.parse(at)) ||
      Math.abs(now - Date.parse(at)) > 15 * 60000,
  };
}
export function jalali(at: string | null, time = false) {
  return at && Number.isFinite(Date.parse(at))
    ? new Date(at).toLocaleString("fa-IR-u-ca-persian", {
        timeZone: "Asia/Tehran",
        dateStyle: "short",
        timeStyle: time ? "short" : undefined,
      })
    : dash;
}
export function bucketLabel(from: number, to: number | null) {
  const unit = (v: number) =>
    v >= 86400
      ? v / 86400 + "d"
      : v >= 3600
        ? v / 3600 + "h"
        : v >= 60
          ? v / 60 + "m"
          : v + "s";
  return to == null ? unit(from) + "+" : unit(from) + "–" + unit(to);
}
