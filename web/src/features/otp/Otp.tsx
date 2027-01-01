import { ApiError } from "../../api/client";
import { useBusiness } from "../../app/Shell";
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  api,
  lines,
  useRows,
  useWrite,
  versioned,
  type Provider,
} from "../../api/client";
import { Drawer, State, ErrorBox, Options } from "../../components/ui";
const apps = "/otp/client-apps",
  templates = "/otp/templates";
const caps = {
  rps_limit: "در ثانیه",
  phone_cooldown_seconds: "فاصله (ثانیه)",
  phone_hourly_cap: "ساعتی",
  phone_daily_cap: "روزانه",
};
const policies: Record<string, string> = {
  FAILOVER_ON_AMBIGUOUS_TIMEOUT: "ارسال از مسیر دوم",
  HOLD_ON_AMBIGUOUS_TIMEOUT: "انتظار برای نتیجه",
};
type App = {
  business_id?: string;
  client_app_id: string;
  app_key: string;
  is_active: boolean;
  ambiguous_timeout_policy: string;
} & Record<keyof typeof caps, number | null>;
type Pattern = {
  template_id: string;
  template_key: string;
  template_version: number;
  provider_pattern_id: string;
  line_type: string;
};
function useDirectory<T>(path: string) {
  const business = useBusiness();
  const scope =
    path === apps && business
      ? "?business_id=" + encodeURIComponent(business)
      : "";
  return useQuery({
    queryKey: [path, scope],
    queryFn: async () =>
      (await api<{ items: T[] | null }>(path + scope)).items ?? [],
  });
}
function KeyModal({ value, close }: { value: string; close: () => void }) {
  const [notice, set] = useState("");
  return (
    <Drawer title="کلید دسترسی جدید" close={close}>
      <p role="alert">
        این کلید فقط یک بار نمایش داده می‌شود. پیش از بستن آن را ذخیره کنید.
      </p>
      <input readOnly dir="ltr" aria-label="X-API-Key" value={value} />
      <button
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(value);
            set("کپی شد");
          } catch {
            set("کلید را دستی کپی کنید");
          }
        }}
      >
        کپی
      </button>
      <span role="status">{notice}</span>
    </Drawer>
  );
}
export function AppEditor({
  id,
  finish,
}: {
  id: string;
  finish: (key?: string) => void;
}) {
  const brands = useRows<{ business_id: string; name_fa: string }>(
    "/businesses",
  );
  const creating = id === "new",
    path = creating ? apps : apps + "/" + id;
  const q = useQuery({
    queryKey: [path, "edit"],
    queryFn: () => versioned<App>(path),
    enabled: !creating,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
  const app = q.data?.data;
  const [error, set] = useState<unknown>(),
    [busy, B] = useState(false);
  const conflict = error instanceof ApiError && error.problem.status === 412;
  if (!creating && !app) return <State q={q}>{null}</State>;
  return (
    <form
      key={q.data?.etag}
      onSubmit={async (e) => {
        e.preventDefault();
        const f = new FormData(e.currentTarget);
        if (
          Number(f.get("phone_hourly_cap")) >
            Number(f.get("phone_daily_cap")) &&
          f.get("phone_daily_cap")
        ) {
          set(new ApiError({ status: 422, error_code: "ERR-SYS-006" }));
          return;
        }
        B(true);
        try {
          const payload = {
            business_id: f.get("business_id") || undefined,
            ...(creating
              ? { app_key: f.get("app_key"), scopes: ["otp:send"] }
              : { rotate_api_key: f.has("rotate") }),
            is_active: f.has("active"),
            ambiguous_timeout_policy: f.get("policy"),
            ...Object.fromEntries(
              Object.keys(caps)
                .filter((k) => f.get(k))
                .map((k) => [k, Number(f.get(k))]),
            ),
          };
          const result = await api<{ api_key?: string }>(
            path,
            creating ? "POST" : "PATCH",
            payload,
            q.data?.etag,
          );
          finish(result.api_key);
        } catch (err) {
          set(err);
        } finally {
          B(false);
        }
      }}
    >
      {conflict ? (
        <div role="alert">
          نسخه برنامه تغییر کرده است.
          <button
            type="button"
            onClick={async () => {
              const r = await q.refetch();
              if (r.isSuccess) set(undefined);
            }}
          >
            بارگذاری نسخه جدید
          </button>
        </div>
      ) : (
        <ErrorBox error={error} />
      )}
      <ErrorBox error={q.error} />
      <fieldset
        disabled={
          busy || conflict || (!creating && (!q.data?.etag || q.isFetching))
        }
      >
        <label>
          کسب‌وکار برنامه
          <select name="business_id" defaultValue={app?.business_id ?? ""}>
            <option value="">بدون تخصیص</option>
            {brands.data?.map((b) => (
              <option key={b.business_id} value={b.business_id}>
                {b.name_fa}
              </option>
            ))}
          </select>
        </label>
        <ErrorBox error={brands.error} />
        <label>
          شناسه برنامه
          <input
            required
            dir="ltr"
            name="app_key"
            pattern="[a-z][a-z0-9_\-]{0,63}"
            readOnly={!creating}
            defaultValue={app?.app_key}
          />
        </label>
        {(Object.keys(caps) as (keyof typeof caps)[]).map((k) => (
          <label key={k}>
            {caps[k]}
            <input
              dir="ltr"
              type="number"
              min="1"
              max="2147483647"
              name={k}
              required={k === "rps_limit"}
              defaultValue={app?.[k] ?? (k === "rps_limit" ? 1 : "")}
              placeholder="پیش‌فرض"
            />
          </label>
        ))}
        <label>
          پاسخ نامشخص
          <select name="policy" defaultValue={app?.ambiguous_timeout_policy}>
            <Options items={policies} />
          </select>
        </label>
        <label>
          <input
            type="checkbox"
            name="active"
            defaultChecked={app?.is_active}
          />
          فعال
        </label>
        {!creating && (
          <label>
            <input type="checkbox" name="rotate" />
            جایگزینی کلید فعلی
          </label>
        )}
        <button className="primary">ذخیره برنامه</button>
      </fieldset>
    </form>
  );
}
function Clients() {
  const brands = useRows<{ business_id: string; name_fa: string }>(
    "/businesses",
  );
  const q = useDirectory<App>(apps),
    cache = useQueryClient();
  const [id, set] = useState(""),
    [key, reveal] = useState("");
  return (
    <>
      <button className="primary" onClick={() => set("new")}>
        برنامه جدید
      </button>
      <State q={q} empty={!q.data?.length}>
        <div className="scroll">
          <table className="tabular-nums">
            <thead>
              <tr>
                <th>برنامه</th>
                <th>کسب‌وکار</th>
                <th>دسترسی</th>
                {Object.values(caps).map((v) => (
                  <th key={v}>{v}</th>
                ))}
                <th>پاسخ نامشخص</th>
              </tr>
            </thead>
            <tbody>
              {q.data?.map((a) => (
                <tr key={a.client_app_id}>
                  <td>
                    <button onClick={() => set(a.client_app_id)}>
                      {a.app_key}
                    </button>
                  </td>
                  <td>
                    {a.business_id
                      ? (brands.data?.find(
                          (b) => b.business_id === a.business_id,
                        )?.name_fa ?? "—")
                      : "بدون انتساب"}
                  </td>
                  <td>
                    <span className="badge">
                      {a.is_active ? "فعال" : "غیرفعال"}
                    </span>
                  </td>
                  {(Object.keys(caps) as (keyof typeof caps)[]).map((k) => (
                    <td key={k}>{a[k] ?? "پیش‌فرض"}</td>
                  ))}
                  <td>{policies[a.ambiguous_timeout_policy]}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </State>
      {id && (
        <Drawer title="تنظیم برنامه" close={() => set("")}>
          <AppEditor
            id={id}
            finish={(secret) => {
              set("");
              reveal(secret ?? "");
              void cache.invalidateQueries({ queryKey: [apps] });
            }}
          />
        </Drawer>
      )}
      {key && <KeyModal value={key} close={() => reveal("")} />}
    </>
  );
}
function Patterns() {
  const q = useDirectory<Pattern>(templates),
    [open, show] = useState(false),
    providers = useRows<Provider>("/providers", {}, open);
  const routes = lines(providers.data ?? [], "SERVICE_PATTERN");
  const write = useWrite(() => show(false));
  return (
    <>
      <button
        className="primary"
        onClick={() => {
          write.reset();
          show(true);
        }}
      >
        پترن جدید
      </button>
      <State q={q} empty={!q.data?.length}>
        {q.data?.map((t) => (
          <article className="bar" key={t.template_id}>
            <bdi>
              {t.template_key} · v{t.template_version}
            </bdi>
            <span>{t.provider_pattern_id}</span>
            <span className="badge">{t.line_type}</span>
          </article>
        ))}
      </State>
      {open && (
        <Drawer title="ثبت پترن خدماتی" close={() => show(false)}>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const f = new FormData(e.currentTarget),
                line = routes.find((l) => l.line_id === f.get("line"));
              if (!line) return;
              const params = String(f.get("params")).trim().split(/\s+/);
              write.mutate({
                path: templates,
                method: "POST",
                body: {
                  template_key: f.get("key"),
                  template_version: Number(f.get("version")),
                  provider_pattern_id: f.get("pattern"),
                  template_body: f.get("body"),
                  line_type: "SERVICE_PATTERN",
                  provider_id: line.provider_id,
                  line_id: line.line_id,
                  parameter_schema: Object.fromEntries(
                    params.map((k) => [k, { required: true }]),
                  ),
                },
              });
            }}
          >
            <label>
              کلید قالب
              <input
                dir="ltr"
                required
                name="key"
                maxLength={64}
                pattern="[a-z][a-z0-9_\-]*"
              />
            </label>
            <label>
              نسخه
              <input
                type="number"
                min="1"
                required
                defaultValue={1}
                name="version"
              />
            </label>
            <label>
              خط خدماتی
              <select required name="line">
                <option value="">انتخاب خط</option>
                {routes.map((l) => (
                  <option key={l.line_id} value={l.line_id}>
                    {l.provider_code} · {l.line_number}
                  </option>
                ))}
              </select>
            </label>
            <ErrorBox error={providers.error} retry={providers.refetch} />
            <label>
              شناسه پترن تأییدشده
              <input required name="pattern" maxLength={160} />
            </label>
            <label>
              متن قالب
              <textarea required name="body" />
            </label>
            <label>
              نام پارامترهای الزامی با فاصله
              <input
                required
                name="params"
                dir="ltr"
                defaultValue="token"
                pattern="[a-zA-Z0-9_]+( [a-zA-Z0-9_]+)*"
              />
            </label>
            <ErrorBox error={write.error} />
            <button className="primary" disabled={write.isPending}>
              ثبت پترن
            </button>
          </form>
        </Drawer>
      )}
    </>
  );
}
type Receipt = {
  created_at: string;
  dispatch_id: string;
  masked_phone: string;
  provider_id: string | null;
  status: string;
  failover_triggered: boolean;
  part_count: number;
  estimated_cost_irr: number;
  actual_cost_irr: number | null;
};
export function masked(value: string) {
  return /^\+989\*{3,}(?:\d{2}|\d{4})$/.test(value) ? value : "—";
}
function Inspector() {
  const business = useBusiness();
  const appsQuery = useDirectory<App>(apps);
  const [status, change] = useState(""),
    [app, select] = useState("");
  const logs = useRows<Receipt>("/otp/dispatches", {
    business_id: business,
    client_app_id: app,
    status,
  });
  const rows = logs.data ?? [];
  return (
    <>
      <div className="tools">
        <select
          aria-label="برنامه ارسال"
          value={app}
          onChange={(e) => select(e.target.value)}
        >
          <option value="">همه برنامه‌ها</option>
          {appsQuery.data?.map((a) => (
            <option key={a.client_app_id} value={a.client_app_id}>
              {a.app_key}
            </option>
          ))}
        </select>
        <select
          aria-label="وضعیت ارسال"
          value={status}
          onChange={(e) => change(e.target.value)}
        >
          <option value="">همه وضعیت‌ها</option>
          {[
            "QUEUED",
            "DISPATCHING",
            "FAILOVER_ATTEMPTING",
            "AMBIGUOUS_PENDING_DLR",
            "ACCEPTED_BY_PROVIDER",
            "FAILED",
            "EXPIRED",
          ].map((s) => (
            <option key={s}>{s}</option>
          ))}
        </select>
      </div>
      <ErrorBox error={appsQuery.error} />
      <ErrorBox error={logs.error} />
      {logs.isLoading ? "بارگیری…" : !rows.length ? "ارسالی موجود نیست." : null}
      <div className="scroll">
        <table className="tabular-nums">
          <thead>
            <tr>
              {[
                "گیرنده",
                "وضعیت",
                "ارائه‌دهنده",
                "مسیر دوم",
                "بخش",
                "قطعی / برآورد (ریال)",
              ].map((v) => (
                <th key={v}>{v}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.dispatch_id}>
                <td>
                  <bdi dir="ltr">{masked(r.masked_phone)}</bdi>
                  <small>
                    {new Date(r.created_at).toLocaleString("fa-IR")}
                  </small>
                </td>
                <td>
                  <span className="badge">{r.status}</span>
                </td>
                <td>
                  <bdi>{r.provider_id ?? "—"}</bdi>
                </td>
                <td>
                  {r.failover_triggered ? (
                    <span className="badge warm">بله</span>
                  ) : (
                    "خیر"
                  )}
                </td>
                <td>{r.part_count}</td>
                <td>
                  {r.actual_cost_irr ?? "—"} / {r.estimated_cost_irr}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
export function Otp() {
  const [tab, set] = useState(0);
  return (
    <section>
      <div className="bar">
        <h1>درگاه رمز یک‌بارمصرف</h1>
        <div className="tools">
          {["برنامه‌ها", "پترن‌ها", "ارسال‌ها"].map((v, i) => (
            <button aria-pressed={tab === i} key={v} onClick={() => set(i)}>
              {v}
            </button>
          ))}
        </div>
      </div>
      {tab === 0 ? <Clients /> : tab === 1 ? <Patterns /> : <Inspector />}
    </section>
  );
}
