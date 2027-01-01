import { it, expect } from "vitest";
import {
  formatNullableCount,
  formatIRR,
  formatPercent,
  ratio,
  isTinyBase,
  wallet,
  jalali,
  funnel,
  bucketLabel,
} from "./analyticsFormat";
it.each([undefined, null, NaN, Infinity])(
  "does not invent data for %s",
  (n) => {
    expect(formatNullableCount(n)).toBe("—");
    expect(formatIRR(n)).toBe("—");
    expect(formatPercent(n)).toBe("—");
  },
);
it("retains real zeros", () => {
  expect(formatNullableCount(0)).toBe("۰");
  expect(formatIRR(0)).toBe("۰ ریال");
  expect(formatPercent(0, 5)).toBe("۰٪");
});
it.each([0, null])("hides percentages with denominator %s", (n) =>
  expect(formatPercent(10, n)).toBe("—"),
);
it("calculates campaign totals and human CTR", () => {
  const data = {
    raw_clicks: 250,
    verified_human_clicks: 200,
    unique_human_clickers: 125,
  };
  expect(funnel(data)).toEqual({ bots: 50, share: 20, invalid: false });
  expect(formatPercent(ratio(data.unique_human_clickers, 1000), 1000)).toBe(
    "۱۲٫۵٪",
  );
  expect(formatPercent(0.099)).toBe("<0.1%");
  expect(formatPercent(0.1)).toBe("۰٫۱٪");
  expect(ratio(1, 0)).toBeNull();
});
it.each([
  [4, 5, 3],
  [4, 4, 5],
  [-1, 0, 0],
])("rejects invalid funnel %#", (r, h, u) => {
  expect(
    funnel({
      raw_clicks: r,
      verified_human_clicks: h,
      unique_human_clickers: u,
    }),
  ).toEqual({ invalid: true, bots: null, share: null });
});
it("keeps tiny bases neutral below five", () => {
  expect(isTinyBase(4)).toBe(true);
  expect(isTinyBase(5)).toBe(false);
});
it("distinguishes stale from below-threshold", () => {
  const at = "2026-01-01T00:00:00Z",
    t = Date.parse(at);
  expect(wallet(500, 500, at, t + 900000)).toEqual({
    low: false,
    stale: false,
  });
  expect(wallet(499, 500, at, t)).toEqual({ low: true, stale: false });
  expect(wallet(null, 500, null, t)).toEqual({ low: false, stale: true });
  expect(wallet(500, 500, at, t + 900001).stale).toBe(true);
});
it("labels open ended bins and Tehran dates", () => {
  expect(bucketLabel(60, 300)).toBe("1m–5m");
  expect(bucketLabel(86400, null)).toBe("1d+");
  expect(jalali("2024-03-19T21:00:00Z")).toContain("۱۴۰۳");
});
