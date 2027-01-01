import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useParams } from "react-router-dom";
import { Plus, Pencil, ArrowRight, Trash2 } from "lucide-react";
import { api, query, useRows, useWrite, type Page } from "../../api/client";
import { Drawer, State, Pager, Options, ErrorBox } from "../../components/ui";
type Biz = {
  business_id: string;
  name_fa: string;
  code: string;
  status: string;
  matomo_site_id: number | null;
  default_utm_source: string;
  is_default: boolean;
};
type Domain = {
  domain_id: string;
  hostname: string;
  domain_role: string;
  status: string;
  tls_status: string;
  is_primary: boolean;
  matomo_site_id_override?: number;
};
type Line = { sender_line_id: string; is_default: boolean };
type Provider = {
  provider_code: string;
  is_active: boolean;
  sender_lines: {
    line_id: string;
    line_type: string;
    line_number: string;
    is_active: boolean;
  }[];
};
type Detail = { business: Biz; domains: Domain[]; sender_lines: Line[] };
const statuses: Record<string, string> = {
  ACTIVE: "فعال",
  SUSPENDED: "معلق",
  ARCHIVED: "بایگانی",
};
const roles: Record<string, string> = {
  SHORT_LINK: "لینک کوتاه",
  FIRST_PARTY_DESTINATION: "مقصد اختصاصی",
  MATOMO_TRACKER: "ردیاب Matomo",
};
const stages: Record<string, string> = {
  ...statuses,
  PENDING_DNS: "در انتظار DNS",
  DNS_VERIFIED: "DNS تأیید شده",
  PENDING: "در انتظار",
  ERROR: "خطا",
};
const root = "/businesses";
function Primary({ id }: { id: string }) {
  const path = root + "/" + id;
  const q = useQuery({ queryKey: [path], queryFn: () => api<Detail>(path) });
  return (
    <bdi dir="ltr">
      {q.isPending ? (
        "…"
      ) : q.error ? (
        <button onClick={() => q.refetch()}>بازخوانی</button>
      ) : (
        (q.data?.domains.find(
          (d) =>
            d.is_primary &&
            d.domain_role === "SHORT_LINK" &&
            d.status === "ACTIVE",
        )?.hostname ?? "—")
      )}
    </bdi>
  );
}
export function Businesses() {
  const [status, filter] = useState(""),
    [stack, set] = useState<string[]>([]),
    [edit, show] = useState<Biz | null>();
  const path = root + query({ status, cursor: stack.at(-1) });
  const q = useQuery({
    queryKey: [path],
    queryFn: () => api<Pick<Page<Biz>, "meta"> & { items: Biz[] }>(path),
  });
  const add = (
    <button className="primary" onClick={() => show(null)}>
      <Plus />
      کسب‌وکار جدید
    </button>
  );
  return (
    <>
      <div className="bar">
        <h1>کسب‌وکارها</h1>
        {add}
      </div>
      <section>
        <div className="tools">
          <select
            aria-label="وضعیت"
            value={status}
            onChange={(e) => {
              filter(e.target.value);
              set([]);
            }}
          >
            <option value="">همه وضعیت‌ها</option>
            <Options items={statuses} />
          </select>
        </div>
        <State q={q} empty={!q.data?.items.length} action={add}>
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  {["نام", "کد", "دامنه اصلی", "شناسه Matomo", "وضعیت", ""].map(
                    (x) => (
                      <th key={x}>{x}</th>
                    ),
                  )}
                </tr>
              </thead>
              <tbody>
                {q.data?.items.map((b) => (
                  <tr key={b.business_id}>
                    <td>
                      <Link className="badge" to={root + "/" + b.business_id}>
                        {b.name_fa}
                      </Link>
                      {b.is_default && " • پیش‌فرض"}
                    </td>
                    <td dir="ltr">{b.code}</td>
                    <td>
                      <Primary id={b.business_id} />
                    </td>
                    <td>{b.matomo_site_id ?? "—"}</td>
                    <td>{statuses[b.status]}</td>
                    <td>
                      <div className="tools">
                        <button onClick={() => show(b)}>
                          <Pencil />
                          ویرایش
                        </button>
                        <Link to={root + "/" + b.business_id}>
                          دامنه‌ها و خطوط
                        </Link>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </State>
        <Pager stack={stack} set={set} next={q.data?.meta.next_cursor} />
      </section>
      {edit !== undefined && <BizForm b={edit} close={() => show(undefined)} />}
    </>
  );
}
function BizForm({ b, close }: { b: Biz | null; close: () => void }) {
  const save = useWrite(close);
  return (
    <Drawer title={b ? "ویرایش کسب‌وکار" : "کسب‌وکار جدید"} close={close}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          const f = new FormData(e.currentTarget);
          save.mutate({
            path: b ? root + "/" + b.business_id : root,
            method: b ? "PATCH" : "POST",
            body: {
              ...Object.fromEntries(f),
              matomo_site_id: Number(f.get("matomo_site_id")) || null,
              is_default: f.has("is_default"),
            },
          });
        }}
      >
        <label>
          نام فارسی
          <input
            name="name_fa"
            required
            maxLength={120}
            defaultValue={b?.name_fa}
          />
        </label>
        <label>
          کد
          <input
            name="code"
            dir="ltr"
            required
            pattern="[a-z][a-z0-9_]{1,47}"
            disabled={!!b}
            defaultValue={b?.code}
          />
        </label>
        <label>
          وضعیت
          <select name="status" defaultValue={b?.status}>
            <Options items={statuses} />
          </select>
        </label>
        <label>
          شناسه Matomo
          <input
            name="matomo_site_id"
            type="number"
            min={1}
            max={2147483647}
            defaultValue={b?.matomo_site_id ?? ""}
          />
        </label>
        <label>
          منبع UTM
          <input
            name="default_utm_source"
            required
            dir="ltr"
            pattern="[a-z0-9_\-]{1,40}"
            defaultValue={b?.default_utm_source ?? "sms"}
          />
        </label>
        <label>
          <input
            type="checkbox"
            name="is_default"
            defaultChecked={b?.is_default}
          />
          پیش‌فرض مجموعه
        </label>
        <ErrorBox error={save.error} />
        <button className="primary" disabled={save.isPending}>
          ذخیره
        </button>
      </form>
    </Drawer>
  );
}
export function Workspace() {
  const path = root + "/" + useParams().id;
  const q = useQuery({ queryKey: [path], queryFn: () => api<Detail>(path) });
  const [lines, tab] = useState(false);
  return (
    <>
      <div className="bar">
        <Link to={root}>
          <ArrowRight />
          کسب‌وکارها
        </Link>
        <h1>{q.data?.business.name_fa}</h1>
      </div>
      <section>
        <div className="tools">
          <button className={!lines ? "active" : ""} onClick={() => tab(false)}>
            دامنه‌های اختصاصی
          </button>
          <button className={lines ? "active" : ""} onClick={() => tab(true)}>
            خطوط ارسال مجاز
          </button>
        </div>
        <State q={q}>
          {q.data &&
            (lines ? (
              <Lines path={path} initial={q.data.sender_lines} />
            ) : (
              <Domains path={path + "/domains"} />
            ))}
        </State>
      </section>
    </>
  );
}
export function Domains({ path }: { path: string }) {
  const q = useQuery({
    queryKey: [path],
    queryFn: () => api<{ items: Domain[] }>(path),
  });
  const [adding, open] = useState(false);
  const write = useWrite(() => open(false));
  const add = (
    <button
      className="primary"
      onClick={() => {
        write.reset();
        open(true);
      }}
    >
      <Plus />
      ثبت دامنه
    </button>
  );
  return (
    <>
      {add}
      {!adding && <ErrorBox error={write.error} />}
      <State q={q} empty={!q.data?.items.length} action={add}>
        <div className="scroll">
          <table>
            <thead>
              <tr>
                {["دامنه", "کاربرد", "وضعیت", "TLS", "Matomo", "عملیات"].map(
                  (t) => (
                    <th key={t}>{t}</th>
                  ),
                )}
              </tr>
            </thead>
            <tbody>
              {q.data?.items.map((d) => {
                const url = path + "/" + d.domain_id;
                function patch(body: object) {
                  write.mutate({ path: url, method: "PATCH", body });
                }
                return (
                  <tr key={url}>
                    <td>
                      <bdi>{d.hostname}</bdi>
                      {d.is_primary && <span className="badge">اصلی</span>}
                    </td>
                    <td>{roles[d.domain_role]}</td>
                    <td>
                      <span className="badge">{stages[d.status]}</span>
                    </td>
                    <td className={d.tls_status === "ERROR" ? "danger" : ""}>
                      {stages[d.tls_status]}
                    </td>
                    <td>{d.matomo_site_id_override ?? "—"}</td>
                    <td>
                      <div className="tools">
                        <button
                          disabled={write.isPending}
                          onClick={() =>
                            write.mutate({
                              path: url + "/verify",
                              method: "POST",
                            })
                          }
                        >
                          راستی‌آزمایی DNS/TLS
                        </button>
                        {d.domain_role === "SHORT_LINK" &&
                          d.status === "ACTIVE" && (
                            <button
                              onClick={() =>
                                patch({ is_primary: !d.is_primary })
                              }
                            >
                              {d.is_primary ? "لغو اصلی" : "انتخاب اصلی"}
                            </button>
                          )}
                        <button
                          disabled={
                            d.status === "SUSPENDED" &&
                            d.tls_status !== "ACTIVE"
                          }
                          onClick={() =>
                            patch({
                              status:
                                d.status === "SUSPENDED"
                                  ? "ACTIVE"
                                  : "SUSPENDED",
                            })
                          }
                        >
                          {d.status === "SUSPENDED" ? "فعال‌سازی" : "تعلیق"}
                        </button>
                        <button
                          aria-label="حذف دامنه"
                          onClick={() =>
                            confirm("دامنه غیرفعال شود؟") &&
                            write.mutate({ path: url, method: "DELETE" })
                          }
                        >
                          <Trash2 />
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </State>
      {adding && (
        <Drawer title="دامنه جدید" close={() => open(false)}>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const f = new FormData(e.currentTarget);
              write.mutate({
                path,
                method: "POST",
                body: {
                  hostname: String(f.get("host")).trim().toLowerCase(),
                  domain_role: f.get("role"),
                  matomo_site_id_override: Number(f.get("site")) || null,
                },
              });
            }}
          >
            <label>
              نام دامنه
              <input
                name="host"
                dir="ltr"
                required
                maxLength={253}
                pattern="([A-Za-z0-9][A-Za-z0-9\-]*\.)+[A-Za-z]{2,63}"
              />
            </label>
            <label>
              کاربرد
              <select name="role">
                <Options items={roles} />
              </select>
            </label>
            <label>
              شناسه جایگزین Matomo
              <input type="number" min={1} max={2147483647} name="site" />
            </label>
            <ErrorBox error={write.error} />
            <button className="primary" disabled={write.isPending}>
              ثبت
            </button>
          </form>
        </Drawer>
      )}
    </>
  );
}
export function Lines({ path, initial }: { path: string; initial: Line[] }) {
  const q = useRows<Provider>("/providers"),
    write = useWrite();
  const [selected, set] = useState(initial);
  const lines = q.data?.flatMap((p) =>
    (p.sender_lines ?? []).map((l) => ({
      ...l,
      provider: p.provider_code,
      enabled: p.is_active && l.is_active && l.line_type === "PROMOTIONAL",
    })),
  );
  return (
    <State q={q} empty={!lines?.length}>
      <span className="badge">اشتراک خط بین کسب‌وکارها مجاز است</span>
      {lines?.map((l) => {
        const item = selected.find((x) => x.sender_line_id === l.line_id);
        return (
          <div className="bar" key={l.line_id}>
            <label
              title={l.line_type !== "PROMOTIONAL" ? "فقط برای OTP" : undefined}
            >
              <input
                type="checkbox"
                checked={!!item}
                disabled={!l.enabled && !item}
                onChange={() =>
                  set(
                    item
                      ? selected.filter((x) => x !== item)
                      : [
                          ...selected,
                          { sender_line_id: l.line_id, is_default: false },
                        ],
                  )
                }
              />
              <bdi>{l.line_number}</bdi> · {l.provider}
              {l.line_type !== "PROMOTIONAL"
                ? " · فقط OTP"
                : !l.enabled
                  ? " · غیرفعال"
                  : ""}
            </label>
            <label>
              <input
                type="checkbox"
                disabled={!item || !l.enabled}
                checked={!!item?.is_default}
                onChange={() =>
                  set(
                    selected.map((x) => ({
                      ...x,
                      is_default: x === item && !item.is_default,
                    })),
                  )
                }
              />
              پیش‌فرض
            </label>
          </div>
        );
      })}
      <ErrorBox error={write.error} />
      <button
        className="primary"
        disabled={write.isPending || selected.length > 500}
        onClick={() =>
          write.mutate({
            path: path + "/sender-lines",
            method: "PUT",
            body: { sender_lines: selected },
          })
        }
      >
        ذخیره خطوط
      </button>
      {write.isSuccess && <span role="status">ذخیره شد</span>}
    </State>
  );
}
