import { useState, type ReactNode } from "react";
import { useQuery, useQueryClient, useIsFetching } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { AlertTriangle, Clock3, RefreshCw } from "lucide-react";
import { useBusiness } from "../../app/Shell";
import { useSession } from "../../auth/Session";
import { api, all, useRows } from "../../api/client";
import {
  breakdown,
  costReport,
  reports,
  type Account,
  type Cost,
  type Summary,
} from "../../api/analytics";
import { EChart } from "../../components/EChart";
import { ErrorBox } from "../../components/ui";
import {
  formatNullableCount as number,
  formatIRR,
  formatPercent,
  dash,
  ratio,
  isTinyBase,
  jalali,
  bucketLabel,
  wallet,
  funnel,
} from "../../lib/analyticsFormat";

type Result<T> = {
  data: T | undefined;
  error: unknown;
  isFetching: boolean;
  refetch: () => unknown;
};
function Panel<T>({
  result,
  children,
}: {
  result: Result<T>;
  children: (value: T) => ReactNode;
}) {
  return (
    <div className="report-stack" aria-busy={result.isFetching}>
      <ErrorBox error={result.error} retry={result.refetch} />
      {result.data === undefined ? (
        !result.error && (
          <div role="status" aria-label="بارگیری" className="skeleton" />
        )
      ) : (
        <>
          {result.isFetching || result.error ? (
            <small role="status">
              {result.isFetching ? "در حال به‌روزرسانی" : "آخرین داده دریافتی"}
            </small>
          ) : null}
          {children(result.data)}
        </>
      )}
    </div>
  );
}
function Empty({ children, action }: { children: string; action?: ReactNode }) {
  return (
    <div className="empty">
      {children}
      {action ?? <Link to="/campaigns">کمپین‌ها</Link>}
    </div>
  );
}
function Switch({
  items,
  value,
  change,
}: {
  items: Record<string, string>;
  value: string;
  change: (v: string) => void;
}) {
  return (
    <div className="segment">
      {Object.entries(items).map(([key, label]) => (
        <button
          key={key}
          aria-pressed={value === key}
          onClick={() => change(key)}
        >
          {label}
        </button>
      ))}
    </div>
  );
}
function Metric({
  label,
  value,
  tone = "traffic",
  children,
}: {
  label: string;
  value: string;
  tone?: string;
  children: ReactNode;
}) {
  return (
    <article className="metric">
      <span>{label}</span>
      <strong className={value === dash ? "neutral" : tone}>
        <bdi>{value}</bdi>
      </strong>
      <small>{children}</small>
    </article>
  );
}
function Warning({ title, children }: { title: string; children: ReactNode }) {
  return (
    <span className="badge warning" title={title}>
      <AlertTriangle />
      {children}
    </span>
  );
}
export function Overview({ data: s }: { data: Summary }) {
  const { invalid, bots, share } = funnel(s);
  const base = s.delivered_count,
    tiny = isTinyBase(base);
  const items: [string, number | null][] = [
    ["تحویل", base],
    ["کلیک خام", s.raw_clicks],
    ["انسانی", s.verified_human_clicks],
    ["یکتا", s.unique_human_clickers],
  ];
  return (
    <>
      <div className="tools">
        <small>{jalali(s.as_of, true)}</small>
        {s.click_capture_partial && (
          <Warning title="ممکن است همه کلیک‌ها ثبت نشده باشند.">
            ثبت ناقص کلیک
          </Warning>
        )}
        {(s.dlr_reconciliation_pending_count ?? 0) > 0 && (
          <Warning title="تطبیق گزارش تحویل هنوز کامل نشده است.">
            در انتظار تحویل {number(s.dlr_reconciliation_pending_count)}
          </Warning>
        )}
        {invalid && (
          <Warning title="تعداد کلیک خام، انسانی و یکتا با هم سازگار نیست.">
            ناسازگاری آمار
          </Warning>
        )}
      </div>
      <div className="report-grid">
        <Metric label="تحویل‌شده" value={number(base)}>
          در انتظار {number(s.dlr_reconciliation_pending_count)}
        </Metric>
        <Metric
          label="کلیک انسانی تاییدشده"
          value={number(s.verified_human_clicks)}
        >
          کلیک خام {number(s.raw_clicks)} · ربات {number(bots)} (
          <bdi>{formatPercent(share, s.raw_clicks)}</bdi>)
        </Metric>
        <Metric label="کلیک‌کننده یکتا" value={number(s.unique_human_clickers)}>
          از {number(s.verified_human_clicks)} کلیک انسانی
        </Metric>
        <Metric
          label="نرخ کلیک انسانی"
          tone={tiny ? "neutral" : "traffic"}
          value={formatPercent(s.human_ctr_pct, base ?? null)}
        >
          پایه {number(base)} تحویل
        </Metric>
        <Metric
          label="هزینه هر کلیک انسانی"
          tone="money"
          value={formatIRR(s.cost_per_human_click_irr)}
        >
          پایه {number(s.verified_human_clicks)} کلیک
        </Metric>
      </div>
      <article>
        <h2>مقایسه تحویل و کلیک</h2>
        {items.some(([, n]) => n != null && n > 0) ? (
          <EChart title="تحویل تا کلیک" items={items} horizontal />
        ) : (
          <Empty>هنوز تحویل یا کلیکی ثبت نشده است.</Empty>
        )}
      </article>
    </>
  );
}
const groups = {
  province: "استان",
  city: "شهر",
  gender: "جنسیت",
  age_bucket: "گروه سنی",
  device_family: "دستگاه",
  os_family: "سیستم‌عامل",
};
const translations: Record<string, string> = {
  unknown: "نامشخص",
  UNKNOWN: "نامشخص",
  MALE: "مرد",
  FEMALE: "زن",
  OTHER: "سایر",
};
function groupName(value: string) {
  if (!value || /@|\d{7}|[۰-۹٠-٩]{7}|https?:|\+98/i.test(value)) return dash;
  return Object.hasOwn(translations, value) ? translations[value] : value;
}
function BreakdownPanel({ id }: { id: string }) {
  const [group, set] = useState("province");
  const q = useQuery({
    queryKey: ["report-breakdown", id, group],
    queryFn: ({ signal }) => breakdown(id, group, signal),
    staleTime: 60000,
    retry: false,
  });
  return (
    <section className="report-stack">
      <div className="bar">
        <h2>توزیع کلیک‌ها</h2>
        <Switch items={groups} value={group} change={set} />
      </div>
      <Panel result={q}>
        {({ histogram, missing, total, data, asOf }) => (
          <>
            <div className="bar">
              <h2>زمان تا اولین کلیک انسانی</h2>
              <small>
                {jalali(asOf, true)} · بدون زمان {number(missing)}
              </small>
            </div>
            {histogram.some((b) => b.count > 0) ? (
              <EChart
                title="زمان اولین کلیک"
                items={histogram.map((b) => [
                  bucketLabel(b.from_sec, b.to_sec),
                  b.count,
                ])}
              />
            ) : (
              <Empty>زمان اولین کلیک ثبت نشده است.</Empty>
            )}
            {data.length ? (
              <div className="scroll">
                <table>
                  <thead>
                    <tr>
                      <th>{groups[group as keyof typeof groups]}</th>
                      <th>کلیک خام</th>
                      <th>انسانی تاییدشده</th>
                      <th>یکتا</th>
                      <th title="سهم از مجموع کلیک‌های انسانی این گزارش">
                        سهم ٪
                      </th>
                    </tr>
                  </thead>
                  {data.map((r) => {
                    const share = ratio(r.verified_human_clicks, total);
                    return (
                      <tbody key={r.group_key}>
                        <tr>
                          <th scope="row">
                            <bdi>{groupName(r.group_label)}</bdi>
                          </th>
                          <td>{number(r.raw_clicks)}</td>
                          <td>{number(r.verified_human_clicks)}</td>
                          <td>{number(r.unique_human_clickers)}</td>
                          <td
                            className={
                              isTinyBase(total) ? "neutral" : "traffic"
                            }
                          >
                            <bdi>{formatPercent(share, total)}</bdi>
                          </td>
                        </tr>
                        <tr aria-hidden="true">
                          <td colSpan={5} className="rank">
                            {share != null && (
                              <span style={{ width: share + "%" }} />
                            )}
                          </td>
                        </tr>
                      </tbody>
                    );
                  })}
                </table>
              </div>
            ) : (
              <Empty>داده‌ای برای این دسته‌بندی وجود ندارد.</Empty>
            )}
          </>
        )}
      </Panel>
    </section>
  );
}
function Clicks({ id }: { id: string }) {
  const summary = useQuery({
    queryKey: ["report-summary", id],
    queryFn: () => api<Summary>(reports(id) + "summary"),
    staleTime: 60000,
    retry: false,
  });
  return (
    <>
      <Panel result={summary}>{(s) => <Overview data={s} />}</Panel>
      <BreakdownPanel id={id} />
    </>
  );
}
type Campaign = { campaign_id: string; business_id?: string; name: string };
function Attribution() {
  const active = useBusiness();
  const { admin } = useSession();
  const brands = useRows<{ business_id: string; name_fa: string }>(
    "/businesses",
    { status: "ACTIVE" },
    admin,
  );
  const [business, filter] = useState(active),
    [selected, select] = useState("");
  const campaigns = useRows<Campaign>("/campaigns", { business_id: business });
  return (
    <Panel result={campaigns}>
      {(list) => {
        const filtered = list.filter(
          (c) => !business || c.business_id === business,
        );
        const id =
          filtered.find((c) => c.campaign_id === selected)?.campaign_id ??
          filtered[0]?.campaign_id;
        const ids = Array.from(
          new Set([
            ...(brands.data ?? []).map((b) => b.business_id),
            ...list.flatMap((c) => (c.business_id ? [c.business_id] : [])),
            ...(business ? [business] : []),
          ]),
        );
        return (
          <>
            <div className="tools">
              <select
                className="report-select"
                aria-label="کسب‌وکار گزارش"
                disabled={!!active}
                value={business}
                onChange={(e) => {
                  filter(e.target.value);
                  select("");
                }}
              >
                <option value="">همه کسب‌وکارها</option>
                {Array.from(new Set([...ids, ...(active ? [active] : [])])).map(
                  (id, i) => (
                    <option value={id} key={id}>
                      {brands.data?.find((b) => b.business_id === id)
                        ?.name_fa ??
                        "کسب‌وکار " + number(i + 1) + " · " + id.slice(-6)}
                    </option>
                  ),
                )}
              </select>
              <select
                className="report-select"
                aria-label="انتخاب کمپین"
                value={id ?? ""}
                onChange={(e) => select(e.target.value)}
                disabled={!id}
              >
                {filtered.map((c) => (
                  <option key={c.campaign_id} value={c.campaign_id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </div>
            {id ? (
              <Clicks key={id} id={id} />
            ) : (
              <Empty>کمپینی برای این کسب‌وکار پیدا نشد.</Empty>
            )}
          </>
        );
      }}
    </Panel>
  );
}
export function Wallet({ account: a }: { account: Account }) {
  const { low, stale } = wallet(
    a.wallet_balance_irr,
    a.low_balance_threshold_irr,
    a.wallet_observed_at,
  );
  return (
    <article className="metric">
      <div className="bar">
        <bdi dir="ltr">
          {a.provider_code} · {a.account_key}
        </bdi>
        <span className="badge">
          {a.account_line_type === "SERVICE_PATTERN"
            ? "خدماتی"
            : a.account_line_type === "PROMOTIONAL"
              ? "تبلیغاتی"
              : dash}
        </span>
      </div>
      <strong className={low || stale ? "wallet-alert" : "money"}>
        {formatIRR(a.wallet_balance_irr)}
      </strong>
      <small>
        آستانه {formatIRR(a.low_balance_threshold_irr)}{" "}
        {!a.is_active && " · غیرفعال"}
      </small>
      {low && (
        <Warning title="موجودی از آستانه حساب کمتر است.">کمبود اعتبار</Warning>
      )}
      <span className={stale ? "badge warning" : "badge"}>
        <Clock3 />
        {stale ? "نیازمند بررسی · " : ""}
        {jalali(a.wallet_observed_at, true)}
      </span>
    </article>
  );
}
const periods = { "7": "۷ روز", "30": "۳۰ روز", "90": "۹۰ روز" };
const present = (c: Cost | null) => (c?.ledger_entry_count ? c : null);
function Costs({ otp }: { otp: boolean }) {
  const business = useBusiness();
  const [days, set] = useState("7");
  const providers = useQuery({
    queryKey: ["report-providers"],
    queryFn: () => all<Account>("/providers"),
    refetchInterval: 60000,
    retry: false,
  });
  const q = useQuery({
    queryKey: ["report-costs", days, otp, business],
    queryFn: () =>
      costReport(Number(days), otp, Date.now(), business || undefined),
    refetchInterval: 60000,
    retry: false,
  });
  return (
    <>
      <div className="bar">
        <h2>موجودی ارائه‌دهندگان</h2>
        <span className="badge">کل مجموعه</span>
      </div>
      <Panel result={providers}>
        {(accounts) =>
          accounts.length ? (
            <div className="report-grid">
              {accounts.map((a) => (
                <Wallet key={a.provider_id} account={a} />
              ))}
            </div>
          ) : (
            <Empty
              action={
                <button onClick={() => providers.refetch()}>تلاش دوباره</button>
              }
            >
              حسابی پیدا نشد.
            </Empty>
          )
        }
      </Panel>
      <div className="bar">
        <h2>
          {otp ? "هزینه و حجم" : "هزینه و حجم تبلیغاتی"}{" "}
          {business ? "کسب‌وکار انتخابی" : "کل مجموعه"}
        </h2>
        <Switch value={days} change={set} items={periods} />
      </div>
      <Panel result={q}>
        {({ from, to, total, campaign, service }) => {
          const current = present(total),
            bulk = present(campaign),
            auth = present(service);
          const traffic: [string, Cost | null][] = [
            ["تبلیغاتی", bulk],
            ...(otp ? [["خدماتی OTP", auth] as [string, Cost | null]] : []),
          ];
          return (
            <>
              <small>
                {jalali(from)} تا {jalali(to, true)} · تهران
              </small>
              <div className="report-grid">
                <Metric label="GSM-7" value={number(current?.gsm7_parts)}>
                  {formatIRR(current?.gsm7_cost_irr)}
                </Metric>
                <Metric label="UCS-2" value={number(current?.ucs2_parts)}>
                  {formatIRR(current?.ucs2_cost_irr)}
                </Metric>
                {current?.daily?.length ? (
                  <details>
                    <summary>هزینه روزانه به ریال</summary>
                    <table>
                      <thead>
                        <tr>
                          <th>روز</th>
                          <th>بخش</th>
                          <th>ریال</th>
                        </tr>
                      </thead>
                      <tbody>
                        {current.daily.map((d) => (
                          <tr key={d.day}>
                            <td>
                              {new Date(d.day).toLocaleDateString("fa-IR", {
                                timeZone: "Asia/Tehran",
                              })}
                            </td>
                            <td>{number(d.parts)}</td>
                            <td>{number(d.cost_irr)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </details>
                ) : null}
                <Metric
                  label="مجموع بخش‌ها"
                  value={number(current?.total_parts)}
                >
                  {number(total?.ledger_entry_count)} رکورد
                </Metric>
                <Metric
                  label="برآورد"
                  tone="money"
                  value={formatIRR(current?.estimated_cost_irr)}
                >
                  {periods[days as keyof typeof periods]}
                </Metric>
                <Metric
                  label="هزینه تطبیق‌یافته"
                  tone="money"
                  value={formatIRR(current?.reconciled_billed_cost_irr)}
                >
                  بازگشت {formatIRR(current?.refunded_cost_irr)}
                </Metric>
                <Metric
                  label="هزینه خالص"
                  tone="money"
                  value={formatIRR(current?.net_billed_cost_irr)}
                >
                  {number(current?.total_parts)} بخش
                </Metric>
                {traffic.map(([label, c]) => (
                  <Metric
                    key={label}
                    label={"خالص " + label}
                    tone="money"
                    value={formatIRR(c?.net_billed_cost_irr)}
                  >
                    {number(c?.total_parts)} بخش
                  </Metric>
                ))}
              </div>
              {!current ? (
                <Empty
                  action={
                    <button
                      onClick={() => (days === "90" ? q.refetch() : set("90"))}
                    >
                      {days === "90" ? "بازخوانی" : "۹۰ روز"}
                    </button>
                  }
                >
                  رکورد هزینه‌ای در این بازه ثبت نشده است.
                </Empty>
              ) : (
                <div className="report-pair">
                  <article>
                    <h2>حجم · بخش</h2>
                    <EChart
                      title="حجم پیامک"
                      items={traffic.map(([k, v]) => [
                        k,
                        v?.total_parts ?? null,
                      ])}
                    />
                  </article>
                  <article>
                    <h2>هزینه تطبیق‌یافته · ریال</h2>
                    <EChart
                      money
                      title="هزینه تطبیق‌یافته"
                      items={traffic.map(([k, v]) => [
                        k,
                        v?.reconciled_billed_cost_irr ?? null,
                      ])}
                    />
                  </article>
                </div>
              )}
            </>
          );
        }}
      </Panel>
    </>
  );
}
export default function Analytics() {
  const client = useQueryClient();
  const predicate = ({ queryKey }: { queryKey: readonly unknown[] }) =>
    String(queryKey[0]).startsWith("report-") || queryKey[0] === "/campaigns";
  const busy = useIsFetching({ predicate }) > 0;
  const { admin, user } = useSession();
  const otp = admin || user.roles.includes("ANALYST");
  const clicks = otp || user.roles.includes("CAMPAIGN_MANAGER");
  const [tab, set] = useState(clicks ? "clicks" : "costs");
  if (!clicks && !user.roles.includes("VIEWER"))
    return <section className="empty">دسترسی گزارش فعال نیست.</section>;
  return (
    <div className="reports tabular-nums">
      <div className="bar">
        <div className="tools">
          <h1>تحلیل کلیک و هزینه</h1>
          <button
            aria-label="بازخوانی گزارش"
            title="بازخوانی گزارش"
            disabled={busy}
            onClick={() => client.refetchQueries({ predicate, type: "active" })}
          >
            <RefreshCw />
          </button>
        </div>
        {clicks && (
          <Switch
            value={tab}
            change={set}
            items={{ clicks: "عملکرد کمپین", costs: "هزینه و اعتبار" }}
          />
        )}
      </div>
      {tab === "clicks" ? <Attribution /> : <Costs otp={otp} />}
    </div>
  );
}
