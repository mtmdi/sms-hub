import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { isValidJalaaliDate, toGregorian, toJalaali } from "jalaali-js";
import { Plus, Tags, Pencil } from "lucide-react";
import {
  api,
  query,
  tag,
  useWrite,
  type Version,
  type Page,
} from "../../api/client";
import { useBusiness } from "../../app/Shell";
import { Drawer, State, ErrorBox, Options, Pager } from "../../components/ui";
import { Custom, split, useAttributes } from "./Attributes";
import { useGeo } from "./geo";
import { useTags } from "./Tags";
type Contact = Version & {
  tag_ids?: string[];
  contact_id: string;
  first_name?: string;
  last_name?: string;
  phone_e164: string;
  gender: string;
  birth_date?: string;
  birth_year?: number;
  province_id?: number;
  city_id?: number;
  opt_out_marketing: boolean;
  effective_opt_out_marketing?: boolean;
  telecom_blacklisted: boolean;
  custom_attributes: Record<string, unknown>;
};
export const digits = (s: string) =>
  s.replace(/[۰-۹٠-٩]/g, (x) => String(x.charCodeAt(0) & 15));
export function phone(s: string) {
  const number = digits(s)
    .replace(/[\s\u200c-\u200f-]/g, "")
    .replace(/^(?:(?:00|\+)?98|0)?(?=9\d{9}$)/, "+98");
  return /^\+989\d{9}$/.test(number) ? number : "";
}
export function birth(s: string) {
  if (!s) return { birth_date: null, birth_year: null };
  const parts = digits(s).split(/[/-]/).map(Number),
    [y, m, d] = parts;
  if (
    !/^\d{4}([/-]\d{1,2}[/-]\d{1,2})?$/.test(digits(s)) ||
    y < 1200 ||
    y > toJalaali(new Date()).jy
  )
    return;
  if (parts.length === 1)
    return { birth_date: null, birth_year: toGregorian(y, 1, 1).gy };
  if (!isValidJalaaliDate(y, m, d)) return;
  const { gy, gm, gd } = toGregorian(y, m, d);
  return {
    birth_year: gy,
    birth_date: [gy, gm, gd].map((x) => String(x).padStart(2, "0")).join("-"),
  };
}
function jalali(c: Contact | null) {
  if (!c?.birth_date) return c?.birth_year ? String(c.birth_year - 621) : "";
  const [y, m, d] = c.birth_date.split("-").map(Number);
  const { jy, jm, jd } = toJalaali(y, m, d);
  return [jy, jm, jd].join("/");
}
function Geo({
  p,
  c,
  change,
}: {
  p: string;
  c: string;
  change: (p: string, c: string) => void;
}) {
  const { provinces, cities, message } = useGeo(p);
  return (
    <>
      {message && <small role="status">{message}</small>}
      <select
        aria-label="استان"
        value={p}
        onChange={(e) => change(e.target.value, "")}
      >
        <option value="">استان</option>
        <Options items={provinces} />
        {p && !provinces[p] && <option value={p}>{p}</option>}
      </select>
      <select
        aria-label="شهر"
        disabled={!p}
        value={c}
        onChange={(e) => change(p, e.target.value)}
      >
        <option value="">شهر</option>
        <Options items={cities[p] ?? {}} />
        {c && !cities[p]?.[c] && <option value={c}>{c}</option>}
      </select>
    </>
  );
}
export function ContactForm({
  row,
  close,
}: {
  row: Contact | null;
  close: () => void;
}) {
  const attrs = useAttributes(),
    save = useWrite(close);
  const [mobile, input] = useState(row?.phone_e164 ?? ""),
    [date, setDate] = useState(jalali(row)),
    [[p, c], geo] = useState([
      String(row?.province_id ?? ""),
      String(row?.city_id ?? ""),
    ]);
  const normalized = phone(mobile),
    birthday = birth(date);
  return (
    <Drawer title={row ? "ویرایش مخاطب" : "مخاطب جدید"} close={close}>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          if (!normalized || !birthday) return;
          const f = new FormData(e.currentTarget),
            custom = { ...row?.custom_attributes };
          for (const a of attrs.data ?? []) {
            if (!a.is_active) continue;
            const k = a.attribute_key,
              v = String(f.get("field." + k) ?? "").trim();
            if (!v) delete custom[k];
            else
              custom[k] =
                a.data_type === "NUMBER"
                  ? Number(v)
                  : a.data_type === "BOOLEAN"
                    ? v === "true"
                    : a.data_type === "STRING_ARRAY"
                      ? split(v)
                      : v;
          }
          save.mutate({
            method: row ? "PATCH" : "POST",
            path: "/contacts" + (row ? "/" + row.contact_id : ""),
            etag: row ? await tag(row.contact_id, row) : undefined,
            body: {
              phone_e164: normalized,
              first_name: f.get("first_name") || null,
              last_name: f.get("last_name") || null,
              gender: f.get("gender"),
              ...(!row || date !== jalali(row) ? birthday : {}),
              province_id: Number(p) || null,
              city_id: Number(c) || null,
              custom_attributes:
                row &&
                JSON.stringify(custom) === JSON.stringify(row.custom_attributes)
                  ? undefined
                  : custom,
            },
          });
        }}
      >
        <label>
          تلفن همراه
          <input
            required
            dir="ltr"
            type="tel"
            value={mobile}
            onChange={(e) => input(e.target.value)}
          />
          <small>
            <bdi>{normalized || (mobile ? "شماره همراه معتبر نیست" : "")}</bdi>
          </small>
        </label>
        <label>
          نام
          <input
            name="first_name"
            maxLength={100}
            defaultValue={row?.first_name ?? ""}
          />
        </label>
        <label>
          نام خانوادگی
          <input
            name="last_name"
            maxLength={100}
            defaultValue={row?.last_name ?? ""}
          />
        </label>
        <label>
          جنسیت
          <select name="gender" defaultValue={row?.gender ?? "UNKNOWN"}>
            <Options
              items={{
                UNKNOWN: "نامشخص",
                MALE: "مرد",
                FEMALE: "زن",
                OTHER: "سایر",
              }}
            />
          </select>
        </label>
        <label title="سال بدون روز و ماه با سال میلادی آغاز فروردین ثبت می‌شود">
          تولد شمسی
          <input
            dir="ltr"
            placeholder="1370/05/21 یا 1370"
            value={date}
            onChange={(e) => setDate(e.target.value)}
          />
          {!birthday && <small className="danger">تاریخ معتبر نیست</small>}
        </label>
        <Geo p={p} c={c} change={(a, b) => geo([a, b])} />
        <State q={attrs}>
          {attrs.data
            ?.filter((a) => a.is_active)
            .map((a) => (
              <Custom
                key={a.attribute_key}
                a={a}
                value={row?.custom_attributes?.[a.attribute_key]}
              />
            ))}
        </State>
        <ErrorBox error={save.error} />
        <button
          className="primary"
          disabled={
            !normalized || !birthday || !attrs.isSuccess || save.isPending
          }
        >
          ذخیره
        </button>
      </form>
    </Drawer>
  );
}
export function Contacts() {
  const business = useBusiness(),
    labels = useTags();
  const [label, filter] = useState(""),
    [draft, typeSearch] = useState(""),
    [term, search] = useState(""),
    [editing, edit] = useState<Contact | null>(),
    [tagging, assign] = useState(""),
    [stack, set] = useState<string[]>([]),
    [[province_id, city_id], geo] = useState(["", ""]);
  const q = useQuery({
    queryKey: [
      "contacts",
      business,
      province_id,
      city_id,
      stack.at(-1),
      term,
      label,
    ],
    gcTime: 0,
    retry: false,
    queryFn: () =>
      api<Page<Contact>>(
        "/contacts" +
          query({
            business_id: business,
            province_id,
            city_id,
            cursor: stack.at(-1),
            limit: "20",
            q: phone(term) || digits(term.trim()),
            tag_id: label,
          }),
      ),
  });
  const write = useWrite();
  const rows = q.data?.data;
  const { cities } = useGeo();
  const add = (
    <button className="primary" onClick={() => edit(null)}>
      <Plus />
      مخاطب جدید
    </button>
  );
  return (
    <>
      <div className="bar">
        <h1>مخاطبان</h1>
        {add}
      </div>
      <section>
        <div className="tools">
          <input
            type="search"
            aria-label="جستجو"
            placeholder="نام یا موبایل"
            value={draft}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                search(draft.trim());
                set([]);
              }
            }}
            onChange={(e) => {
              typeSearch(e.target.value);
              if (!e.target.value) {
                search("");
                set([]);
              }
            }}
          />
          <button
            onClick={() => {
              search(draft.trim());
              set([]);
            }}
          >
            جستجو
          </button>
          <Geo
            p={province_id}
            c={city_id}
            change={(p, c) => {
              geo([p, c]);
              set([]);
            }}
          />
          <ErrorBox error={labels.error} />
          <select
            aria-label="برچسب"
            value={label}
            onChange={(e) => {
              filter(e.target.value);
              set([]);
            }}
          >
            <option value="">همه برچسب‌ها</option>
            {(labels.data ?? []).map((x) => (
              <option key={x.tag_id} value={x.tag_id}>
                {x.label_fa}
              </option>
            ))}
          </select>
        </div>
        <ErrorBox error={labels.error} />
        <ErrorBox error={write.error} />
        <State
          q={q}
          empty={!rows?.length}
          action={
            q.data?.meta.next_cursor ? (
              <span>برای ادامه جستجو «بعدی» را بزنید.</span>
            ) : (
              add
            )
          }
        >
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  {[
                    "مخاطب",
                    "تلفن همراه",
                    "شهر",
                    "تبلیغات",
                    "مخابرات",
                    "عملیات",
                  ].map((x) => (
                    <th key={x}>{x}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows?.map((r) => {
                  const blocked =
                    r.effective_opt_out_marketing ?? r.opt_out_marketing;
                  return (
                    <tr key={r.contact_id}>
                      <td>
                        {[r.first_name, r.last_name].join(" ").trim() || "—"}
                      </td>
                      <td dir="ltr" className="tabular-nums">
                        {r.phone_e164}
                      </td>
                      <td>
                        {cities[r.province_id ?? ""]?.[r.city_id ?? ""] ?? "—"}
                      </td>
                      <td>
                        <span className="badge">
                          {blocked ? "لغو شده" : "مجاز"}
                        </span>
                      </td>
                      <td>
                        {r.telecom_blacklisted ? (
                          <span className="danger">مسدود مخابراتی</span>
                        ) : (
                          "—"
                        )}
                      </td>
                      <td>
                        <div className="tools">
                          <button
                            aria-label="ویرایش مخاطب"
                            onClick={() => edit(r)}
                          >
                            <Pencil />
                          </button>
                          <button
                            aria-label="برچسب‌ها"
                            onClick={() => assign(r.contact_id)}
                          >
                            <Tags />
                          </button>
                          <button
                            disabled={blocked || write.isPending}
                            onClick={() => {
                              if (
                                confirm(
                                  business
                                    ? "تبلیغات فقط برای کسب‌وکار انتخاب‌شده لغو شود؟ رمز یک‌بارمصرف و سایر کسب‌وکارها تغییری نمی‌کنند."
                                    : "تبلیغات کل مجموعه لغو شود؟ رمز یک‌بارمصرف تغییری نمی‌کند.",
                                )
                              )
                                write.mutate({
                                  path:
                                    "/contacts/" + r.contact_id + "/opt-out",
                                  method: "POST",
                                  body: business
                                    ? { business_id: business }
                                    : {},
                                });
                            }}
                          >
                            لغو تبلیغات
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
        <Pager stack={stack} set={set} next={q.data?.meta.next_cursor} />
      </section>
      {editing !== undefined && (
        <ContactForm row={editing} close={() => edit(undefined)} />
      )}
      {tagging && (
        <Drawer title="برچسب‌های مخاطب" close={() => assign("")}>
          <State q={labels} empty={!labels.data?.length}>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                write.mutate(
                  {
                    path: "/contacts/" + tagging + "/tags",
                    method: "PUT",
                    body: {
                      tag_ids: new FormData(e.currentTarget).getAll("tag"),
                    },
                  },
                  { onSuccess: () => assign("") },
                );
              }}
            >
              {labels.data?.map((t) => (
                <label key={t.tag_id}>
                  <input
                    type="checkbox"
                    name="tag"
                    value={t.tag_id}
                    defaultChecked={rows
                      ?.find((x) => x.contact_id === tagging)
                      ?.tag_ids?.includes(t.tag_id)}
                  />
                  {t.label_fa}
                </label>
              ))}
              <ErrorBox error={write.error} />
              <button disabled={write.isPending}>ذخیره برچسب‌ها</button>
            </form>
          </State>
        </Drawer>
      )}
    </>
  );
}
