import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { isValidJalaaliDate, toGregorian } from "jalaali-js";
import {
  api,
  versioned,
  lines,
  useRows,
  useWrite,
  query,
  type Page,
  type Provider,
} from "../../api/client";
import { Drawer, State, ErrorBox, Pager, Options } from "../../components/ui";
import { useBusiness } from "../../app/Shell";
import { useSession } from "../../auth/Session";
import { smsParts, renderSample } from "../../lib/smsParts";

type Domain = {
  hostname: string;
  domain_id: string;
  domain_role: string;
  status: string;
};
type Detail = { domains: Domain[]; sender_lines: { sender_line_id: string }[] };
type Campaign = {
  created_at: string;
  campaign_id: string;
  name: string;
  business_id: string;
  segment_id: string;
  line_id: string;
  short_domain_id: string;
  landing_url: string;
  message_template: string;
  opt_out_suffix: string;
  budget_cap_irr: number;
  status: string;
  scheduled_at?: string;
  exclude_known_blacklisted: boolean;
  override_frequency_cap: boolean;
  override_reason: string;
  attach_opaque_click_token: boolean;
  snapshot_revision: number;
  snapshot_recipient_count: number | null;
  snapshot_part_count: number | null;
  estimated_cost_irr: number | null;
  blacklist_warning?: {
    known_blacklisted_count: number;
    projected_waste_irr: number;
  };
};
const labels: Record<string, string> = {
  DRAFT: "پیش‌نویس",
  SCHEDULED: "زمان‌بندی",
  PREPARING_SNAPSHOT: "در حال برآورد",
  READY_FOR_APPROVAL: "منتظر تأیید",
  RUNNING: "در حال ارسال",
  PAUSED: "متوقف",
  COMPLETED: "کامل",
  CANCELLED: "لغو شده",
  FAILED: "ناموفق",
};
export function tokenAllowed(url: string, domains: Domain[]) {
  try {
    const u = new URL(url);
    return (
      u.protocol === "https:" &&
      !u.username &&
      !u.password &&
      !u.port &&
      domains.some(
        (d) =>
          d.status === "ACTIVE" &&
          d.domain_role === "FIRST_PARTY_DESTINATION" &&
          d.hostname.toLowerCase() === u.hostname,
      )
    );
  } catch {
    return false;
  }
}
export function promotional(providers: Provider[], detail?: Detail) {
  return lines(providers, "PROMOTIONAL").filter((l) =>
    detail?.sender_lines?.some((x) => x.sender_line_id === l.line_id),
  );
}
export function schedule(date: string, time: string) {
  if (
    !/^\d{4}\/\d\d\/\d\d$/.test(date) ||
    !/^([01]\d|2[0-3]):[0-5]\d$/.test(time)
  )
    return;
  const [y, m, d] = date.split("/").map(Number);
  if (!isValidJalaaliDate(y, m, d)) return;
  const { gy, gm, gd } = toGregorian(y, m, d);
  const [h, min] = time.split(":").map(Number);
  return new Date(Date.UTC(gy, gm - 1, gd, h, min - 210)).toISOString();
}
const fmt = (v?: number | null) => v?.toLocaleString("fa") ?? "—";
const root = "/campaigns";
function Composer({
  item,
  etag,
  close,
}: {
  item?: Campaign;
  etag?: string;
  close: () => void;
}) {
  const { admin } = useSession();
  const context = useBusiness();
  const [biz, setBiz] = useState(item?.business_id ?? context),
    [line, setLine] = useState(item?.line_id ?? ""),
    [domain, setDomain] = useState(item?.short_domain_id ?? "");
  const [url, setUrl] = useState(item?.landing_url ?? ""),
    [token, setToken] = useState(item?.attach_opaque_click_token ?? false),
    [override, setOverride] = useState(item?.override_frequency_cap ?? false),
    [text, setText] = useState(item?.message_template ?? "");
  const businesses = useRows<{
    business_id: string;
    name_fa: string;
    status: string;
  }>("/businesses");
  const segments = useRows<{ segment_id: string; name: string }>("/segments");
  const providers = useRows<Provider>("/providers");
  const path = "/businesses/" + biz;
  const detail = useQuery({
    queryKey: [path],
    queryFn: () => api<Detail>(path),
    enabled: !!biz,
  });
  const domains = detail.data?.domains ?? [],
    short = domains.filter(
      (d) => d.status === "ACTIVE" && d.domain_role === "SHORT_LINK",
    ),
    host = short.find((d) => d.domain_id === domain)?.hostname;
  const allowed = tokenAllowed(url, domains) && text.includes("{{short_link}}");
  const routes = promotional(providers.data ?? [], detail.data),
    route = routes.find((l) => l.line_id === line);
  const sample = renderSample(text, host ?? "", item?.opt_out_suffix),
    parts = smsParts(sample),
    raw = smsParts(text);
  const save = useWrite(close);
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (!route || !host) return;
        const f = new FormData(e.currentTarget);
        save.mutate({
          method: item ? "PATCH" : "POST",
          path: item ? root + "/" + item.campaign_id : root,
          etag,
          body: {
            business_id: biz,
            provider_id: route.provider_id,
            line_id: line,
            short_domain_id: domain,
            name: f.get("name"),
            segment_id: f.get("segment"),
            message_template: text,
            landing_url: url || null,
            budget_cap_irr: Number(f.get("budget")),
            exclude_known_blacklisted: f.has("exclude"),
            attach_opaque_click_token: allowed && token,
            ...(admin
              ? {
                  override_frequency_cap: override,
                  override_reason: override ? f.get("reason") : null,
                }
              : {}),
          },
        });
      }}
    >
      {[businesses, segments, providers, detail].map((q, i) => (
        <ErrorBox key={i} error={q.error} retry={q.refetch} />
      ))}
      <label>
        نام کمپین
        <input required name="name" defaultValue={item?.name} />
      </label>
      <label>
        کسب‌وکار
        <select
          required
          value={biz}
          onChange={(e) => {
            setBiz(e.target.value);
            setLine("");
            setDomain("");
            setToken(false);
          }}
        >
          <option value="">انتخاب کنید</option>
          {businesses.data
            ?.filter((b) => b.status === "ACTIVE")
            .map((b) => (
              <option key={b.business_id} value={b.business_id}>
                {b.name_fa}
              </option>
            ))}
        </select>
      </label>
      <label>
        خط تبلیغاتی
        <select required value={line} onChange={(e) => setLine(e.target.value)}>
          <option value="">انتخاب خط</option>
          {routes.map((l) => (
            <option key={l.line_id} value={l.line_id}>
              {l.provider_code} · {l.line_number}
            </option>
          ))}
        </select>
      </label>
      <label>
        دامنه کوتاه
        <select
          required
          value={domain}
          onChange={(e) => setDomain(e.target.value)}
        >
          <option value="">انتخاب دامنه</option>
          {short.map((d) => (
            <option key={d.domain_id} value={d.domain_id}>
              {d.hostname}
            </option>
          ))}
        </select>
      </label>
      <label>
        گروه مخاطبان
        <select required name="segment" defaultValue={item?.segment_id ?? ""}>
          <option value="">انتخاب گروه</option>
          {segments.data?.map((s) => (
            <option key={s.segment_id} value={s.segment_id}>
              {s.name}
            </option>
          ))}
        </select>
      </label>
      <label>
        متن پیام
        <textarea
          required
          rows={4}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </label>
      <div className="tools">
        {Object.entries({
          "first_name|دوست": "نام",
          "last_name|گرامی": "نام خانوادگی",
          short_link: "لینک کوتاه",
        }).map(([k, v]) => (
          <button
            type="button"
            key={k}
            onClick={() => setText(text + "{{" + k + "}}")}
          >
            + {v}
          </button>
        ))}
      </div>
      <article aria-live="polite">
        <small>نمونه نهایی</small>
        <p style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
          {sample}
        </p>
        <div className="tools">
          <span className={parts.trigger ? "badge warm" : "badge gsm"}>
            {parts.encoding}
          </span>
          {parts.charCount} نویسه · {parts.partCount} بخش ·{" "}
          {parts.remainingInCurrentPart} باقی‌مانده
        </div>
        <meter
          max={parts.capacity}
          value={parts.capacity - parts.remainingInCurrentPart}
        />
        {parts.zwnj && <span className="badge warm">نیم‌فاصله ZWNJ</span>}
        <small>
          {raw.trigger
            ? "خارج از GSM · U+" +
              raw.trigger.codePointAt(0)?.toString(16).toUpperCase()
            : "متن GSM-7 است. پسوند لغو، پیام را به UCS-2 تبدیل می‌کند."}
        </small>
      </article>
      <label>
        مقصد
        <input
          dir="ltr"
          type="url"
          required={text.includes("{{short_link}}")}
          value={url}
          onChange={(e) => {
            setUrl(e.target.value);
            setToken(false);
          }}
        />
      </label>
      <label title="فقط لینک کوتاه با مقصد اختصاصی فعال همین کسب‌وکار">
        <input
          type="checkbox"
          disabled={!allowed}
          checked={allowed && token}
          onChange={(e) => setToken(e.target.checked)}
        />
        افزودن شناسه ناشناس کلیک
      </label>
      <label>
        سقف بودجه (ریال)
        <input
          type="number"
          required
          name="budget"
          min="0"
          max={Number.MAX_SAFE_INTEGER}
          defaultValue={item?.budget_cap_irr}
        />
      </label>
      <label>
        <input
          type="checkbox"
          name="exclude"
          defaultChecked={item?.exclude_known_blacklisted ?? true}
        />
        حذف فهرست سیاه مخابرات
      </label>
      {admin && (
        <>
          <label>
            <input
              type="checkbox"
              checked={override}
              onChange={(e) => setOverride(e.target.checked)}
            />
            عبور از سقف تکرار
          </label>
          {override && (
            <input
              name="reason"
              required
              minLength={10}
              placeholder="دلیل استثنا (حداقل ۱۰ نویسه)"
            />
          )}
        </>
      )}
      <ErrorBox error={save.error} />
      <button
        className="primary"
        disabled={!route || !host || save.isPending || (!!item && !etag)}
      >
        {item ? "ذخیره تغییرات" : "ثبت پیش‌نویس"}
      </button>
    </form>
  );
}
function DetailPanel({
  id,
  close,
  manage,
}: {
  id: string;
  close: () => void;
  manage: boolean;
}) {
  const path = root + "/" + id;
  const q = useQuery({
    queryKey: [path],
    queryFn: () => versioned<Campaign>(path),
    refetchInterval: (q) =>
      q.state.data?.data.status === "PREPARING_SNAPSHOT" ? 3000 : false,
  });
  const c = q.data?.data,
    etag = q.data?.etag;
  const [tab, setTab] = useState("overview"),
    [date, setDate] = useState(""),
    [time, setTime] = useState("09:00");
  const when = schedule(date, time);
  const action = useWrite(() => {
    setDate("");
    void q.refetch();
  });
  const busy = !etag || action.isPending || q.isFetching;
  const run = (op: string, body?: object) =>
    action.mutate({ path: path + "/" + op, method: "POST", etag, body });
  return (
    <State q={q}>
      {c && (
        <>
          <h3>
            {c.name} · {labels[c.status]}
          </h3>
          <div className="tools">
            <button onClick={() => setTab("overview")}>عملیات</button>
            <button onClick={() => setTab("delivery")}>گیرندگان و تحویل</button>
            {manage && c.status === "DRAFT" && (
              <button onClick={() => setTab("edit")}>ویرایش</button>
            )}
          </div>
          {tab === "edit" ? (
            <Composer key={etag} item={c} etag={etag} close={close} />
          ) : (
            <>
              <p>{c.message_template}</p>
              <article>
                مخاطبان {fmt(c.snapshot_recipient_count)} · بخش{" "}
                {fmt(c.snapshot_part_count)} · برآورد{" "}
                {fmt(c.estimated_cost_irr)} ریال
              </article>
              {tab === "delivery" ? (
                <Delivery campaign={c} detail />
              ) : (
                <>
                  {c.scheduled_at && (
                    <p>
                      {new Date(c.scheduled_at).toLocaleString("fa-IR", {
                        timeZone: "Asia/Tehran",
                      })}
                    </p>
                  )}
                  {manage && (
                    <fieldset disabled={busy}>
                      {c.status === "DRAFT" && (
                        <>
                          <label>
                            تاریخ شمسی تهران
                            <input
                              dir="ltr"
                              placeholder="1406/01/01"
                              value={date}
                              onChange={(e) => setDate(e.target.value)}
                            />
                          </label>
                          <input
                            aria-label="ساعت تهران"
                            type="time"
                            value={time}
                            onChange={(e) => setTime(e.target.value)}
                          />
                          <small>ساعات سکوت تهران ۲۲ تا ۸ صبح</small>
                          <button
                            disabled={!when || Date.parse(when) <= Date.now()}
                            onClick={() =>
                              action.mutate({
                                path,
                                method: "PATCH",
                                etag,
                                body: { scheduled_at: when },
                              })
                            }
                          >
                            زمان‌بندی
                          </button>
                        </>
                      )}
                      {["SCHEDULED", "READY_FOR_APPROVAL"].includes(
                        c.status,
                      ) && (
                        <button onClick={() => run("prepare-snapshot")}>
                          برآورد مخاطب و هزینه
                        </button>
                      )}
                      {c.blacklist_warning && (
                        <p role="alert">
                          فهرست سیاه{" "}
                          {fmt(c.blacklist_warning.known_blacklisted_count)} ·
                          اتلاف {fmt(c.blacklist_warning.projected_waste_irr)}{" "}
                          ریال
                        </p>
                      )}
                      {c.status === "READY_FOR_APPROVAL" && (
                        <button
                          className="primary"
                          onClick={() =>
                            confirm(
                              "برآورد و هشدارها را تأیید و ارسال را آغاز می‌کنید؟",
                            ) &&
                            run("approve-and-launch", {
                              snapshot_revision: c.snapshot_revision,
                              acknowledge_blacklist_warning:
                                !!c.blacklist_warning,
                            })
                          }
                        >
                          تأیید و اجرا
                        </button>
                      )}
                      {c.status === "RUNNING" && (
                        <button onClick={() => run("pause")}>توقف</button>
                      )}
                      {c.status === "PAUSED" && (
                        <button onClick={() => run("resume")}>ادامه</button>
                      )}
                      {!["COMPLETED", "CANCELLED", "FAILED"].includes(
                        c.status,
                      ) && (
                        <button
                          className="danger"
                          onClick={() =>
                            confirm("کمپین لغو شود؟") && run("cancel")
                          }
                        >
                          لغو کمپین
                        </button>
                      )}
                    </fieldset>
                  )}
                  <ErrorBox error={action.error} retry={q.refetch} />
                </>
              )}
            </>
          )}
        </>
      )}
    </State>
  );
}
export function Campaigns() {
  const { admin, user } = useSession(),
    manage = admin || user.roles.includes("CAMPAIGN_MANAGER");
  const business = useBusiness(),
    [status, setStatus] = useState(""),
    [stack, set] = useState<string[]>([]),
    [id, open] = useState("");
  const q = useQuery({
    queryKey: [root, status, business, stack],
    queryFn: async () => {
      let cursor = stack.at(-1);
      for (;;) {
        const p: Page<Campaign> = await api(root + query({ status, cursor }));
        const data = (p.data ?? []).filter(
          (c) => !business || c.business_id === business,
        );
        if (data.length || !p.meta.next_cursor) return { ...p, data };
        cursor = p.meta.next_cursor;
      }
    },
  });
  return (
    <section>
      <div className="bar">
        <h1>کمپین‌ها</h1>
        <select
          aria-label="وضعیت"
          value={status}
          onChange={(e) => {
            setStatus(e.target.value);
            set([]);
          }}
        >
          <option value="">همه وضعیت‌ها</option>
          <Options items={labels} />
        </select>
        {manage && (
          <button className="primary" onClick={() => open("new")}>
            کمپین جدید
          </button>
        )}
      </div>
      <State q={q} empty={!q.data?.data.length}>
        <div className="scroll">
          <table className="tabular-nums">
            <thead>
              <tr>
                {[
                  "کمپین",
                  "وضعیت",
                  "هدف",
                  "ارسال",
                  "تحویل",
                  "بخش",
                  "برآورد (ریال)",
                  "قطعی (ریال)",
                ].map((v) => (
                  <th key={v}>{v}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {q.data?.data.map((c) => (
                <tr key={c.campaign_id}>
                  <td>
                    <button onClick={() => open(c.campaign_id)}>
                      {c.name}
                    </button>
                  </td>
                  <td>
                    <span className="badge">{labels[c.status]}</span>
                  </td>
                  <td>{fmt(c.snapshot_recipient_count)}</td>
                  <Delivery campaign={c} />
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </State>
      <Pager stack={stack} set={set} next={q.data?.meta.next_cursor} />
      {id && (
        <Drawer
          title={id === "new" ? "کمپین جدید" : "جزئیات کمپین"}
          close={() => open("")}
        >
          {id === "new" ? (
            <Composer close={() => open("")} />
          ) : (
            <DetailPanel id={id} close={() => open("")} manage={manage} />
          )}
        </Drawer>
      )}
    </section>
  );
}

function Delivery({
  campaign: c,
  detail = false,
}: {
  campaign: Campaign;
  detail?: boolean;
}) {
  const { admin, user } = useSession();
  const summary = useQuery({
    queryKey: [root, c.campaign_id, "summary"],
    enabled:
      !!c.snapshot_revision &&
      (admin ||
        user.roles.some((r) => ["CAMPAIGN_MANAGER", "ANALYST"].includes(r))),
    staleTime: 60000,
    queryFn: () =>
      api<{
        delivered_count: number;
        dlr_reconciliation_pending_count: number;
      }>(root + "/" + c.campaign_id + "/analytics/summary"),
  });
  const costs = useQuery({
    queryKey: ["/reports/costs", c.campaign_id],
    enabled:
      !!c.snapshot_revision &&
      Date.now() - Date.parse(c.created_at) < 366 * 86400000,
    staleTime: 60000,
    queryFn: () =>
      api<{ net_billed_cost_irr: number | null; ledger_entry_count: number }>(
        "/reports/costs" +
          query({
            from: c.created_at,
            to: new Date().toISOString(),
            traffic_type: "CAMPAIGN",
            campaign_id: c.campaign_id,
          }),
      ),
  });
  const delivered = fmt(summary.data?.delivered_count),
    actual = fmt(
      costs.data?.ledger_entry_count ? costs.data.net_billed_cost_irr : null,
    );
  if (detail)
    return (
      <>
        <p>
          تحویل {delivered} · منتظر گزارش{" "}
          {fmt(summary.data?.dlr_reconciliation_pending_count)} · قطعی {actual}{" "}
          ریال
        </p>
        <small>فهرست گیرندگان و تعداد ارسال در دسترس نیست.</small>
        <ErrorBox error={summary.error} retry={summary.refetch} />
        <ErrorBox error={costs.error} retry={costs.refetch} />
      </>
    );
  return (
    <>
      <td>—</td>
      <td>{delivered}</td>
      <td>{fmt(c.snapshot_part_count)}</td>
      <td>{fmt(c.estimated_cost_irr)}</td>
      <td>{actual}</td>
    </>
  );
}
