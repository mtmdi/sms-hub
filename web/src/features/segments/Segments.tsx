import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Plus, X } from "lucide-react";
import { api, tag, useRows, useWrite, type Version } from "../../api/client";
import { useBusiness } from "../../app/Shell";
import { Options, State, ErrorBox } from "../../components/ui";
import { split, useAttributes, type Attribute } from "../crm/Attributes";
import { digits } from "../crm/Contacts";
import { useGeo, type Names } from "../crm/geo";
type Group = { op: "AND" | "OR" | "NOT"; children: Node[] };
type Rule = { field: string; operator: string; value: unknown };
type Node =
  | { predicate: "has_tag"; tag_id: string }
  | Group
  | Rule
  | { predicate: "clicked_campaign"; campaign_id: string }
  | { predicate: "not_sent_sms_in_last_days"; days: number };
type Saved = Version & {
  segment_id: string;
  name: string;
  filter_ast: Node;
  segment_version: number;
};
const stats = {
  matched_total: "کل تطابق‌یافته",
  opted_out_excluded: "لغو اشتراک‌شده",
  known_blacklisted_count: "بلک‌لیست مخابرات",
  reachable_estimate: "برآورد قابل‌ارسال",
};
type Counts = Record<keyof typeof stats, number>;
const ops: Record<string, string> = {
  EQ: "برابر",
  NE: "نابرابر",
  IN: "یکی از",
  NOT_IN: "هیچ‌یک از",
  BETWEEN: "بین",
  GT: "بیشتر از",
  GTE: "حداقل",
  LT: "کمتر از",
  LTE: "حداکثر",
  CONTAINS: "شامل",
  EXISTS: "دارای مقدار",
};
const genders = { MALE: "مرد", FEMALE: "زن", OTHER: "سایر", UNKNOWN: "نامشخص" };
type Field = { label: string; kind: string; options?: Record<string, string> };
type Fields = Record<string, Field>;
function fields(
  attrs: Attribute[],
  provinces: Names = {},
  cities: Record<string, Names> = {},
): Fields {
  const out: Fields = {
    gender: { label: "جنسیت", kind: "ENUM", options: genders },
    province_id: { label: "استان", kind: "NUMBER", options: provinces },
    city_id: {
      label: "شهر",
      kind: "NUMBER",
      options: Object.assign({}, ...Object.values(cities)),
    },
    birth_year: { label: "سال تولد میلادی", kind: "NUMBER" },
    birth_date: { label: "تاریخ تولد میلادی", kind: "DATE" },
    has_tag: { label: "برچسب", kind: "EVENT", options: {} },
    clicked_campaign: { label: "کلیک روی کمپین", kind: "EVENT" },
    not_sent_sms_in_last_days: {
      label: "بدون ارسال در روزهای اخیر",
      kind: "EVENT",
    },
  };
  for (const a of attrs)
    if (a.is_active && a.is_filterable)
      out["custom." + a.attribute_key] = {
        label: a.display_label_fa,
        kind: a.data_type,
        options: a.enum_options?.length
          ? Object.fromEntries(a.enum_options.map((x) => [x, x]))
          : undefined,
      };
  return out;
}
function operators(f: Field, key: string) {
  if (f.kind === "STRING_ARRAY") return ["CONTAINS", "EXISTS"];
  const base = ["EQ", "NE", "EXISTS"];
  if (f.kind === "BOOLEAN") return base;
  if (!key.startsWith("custom.") || ["STRING", "ENUM"].includes(f.kind))
    base.push("IN", "NOT_IN");
  if (!f.options && ["DATE", "NUMBER"].includes(f.kind))
    base.push("GT", "GTE", "LT", "LTE", "BETWEEN");
  return base;
}
const rule = (): Rule => ({ field: "gender", operator: "EQ", value: "MALE" });
const group = (): Group => ({ op: "AND", children: [rule()] });
export function serialize(node: Node, dict = fields([])): Node {
  function walk(n: Node): Node {
    if ("op" in n) return { ...n, children: n.children.map(walk) };
    if ("predicate" in n) {
      if (n.predicate === "has_tag") {
        if (
          !/^[a-f0-9]{8}-[a-f0-9]{4}-7[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/.test(
            n.tag_id,
          )
        )
          throw Error();
        return n;
      }
      if (
        n.predicate === "clicked_campaign"
          ? !/^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(
              n.campaign_id,
            )
          : !Number.isInteger(n.days) || n.days < 1 || n.days > 365
      )
        throw Error();
      return n;
    }
    const { field, operator, value } = n,
      f = dict[field];
    if (!f || !operators(f, field).includes(operator)) throw Error();
    function convert(x: unknown) {
      const v = String(x).trim();
      if (!v) throw Error();
      if (operator === "EXISTS" || f.kind === "BOOLEAN") return v === "true";
      if (f.kind === "NUMBER") {
        const num = Number(digits(v));
        if (!Number.isFinite(num)) throw Error();
        return num;
      }
      return v;
    }
    if (["IN", "NOT_IN", "BETWEEN"].includes(operator)) {
      const a = (Array.isArray(value) ? value : split(String(value))).map(
        convert,
      );
      if (!a.length || a.length > 100) throw Error();
      if (operator === "BETWEEN") {
        if (a.length !== 2) throw Error();
        return {
          op: "AND",
          children: [
            { field, operator: "GTE", value: a[0] },
            { field, operator: "LTE", value: a[1] },
          ],
        };
      }
      const inside = { field, operator: "IN", value: a };
      return operator === "IN" ? inside : { op: "NOT", children: [inside] };
    }
    return { field, operator, value: convert(value) };
  }
  const out = walk(node);
  let count = 0;
  function check(n: Node, depth: number) {
    if (++count > 100 || depth > 8) throw Error();
    if ("op" in n) {
      if (
        !n.children.length ||
        n.children.length > 20 ||
        (n.op === "NOT" && n.children.length !== 1)
      )
        throw Error();
      n.children.forEach((c) => check(c, depth + 1));
    }
  }
  check(out, 1);
  return out;
}
function Builder({
  n,
  update,
  dict,
  depth = 1,
}: {
  n: Node;
  update: (n: Node) => void;
  dict: Fields;
  depth?: number;
}) {
  if ("op" in n) {
    const full = n.children.length >= 20 || n.op === "NOT";
    return (
      <fieldset>
        <div className="tools">
          <select
            aria-label="منطق گروه"
            value={n.op}
            onChange={(e) =>
              update({ ...n, op: e.target.value as Group["op"] })
            }
          >
            <option value="AND">همه شرط‌ها</option>
            <option value="OR">یکی از شرط‌ها</option>
            <option value="NOT" disabled={n.children.length !== 1}>
              نقیض
            </option>
          </select>
          <button
            disabled={full || depth >= 8}
            onClick={() => update({ ...n, children: [...n.children, rule()] })}
          >
            <Plus />
            شرط
          </button>
          <button
            disabled={full || depth >= 7}
            onClick={() => update({ ...n, children: [...n.children, group()] })}
          >
            <Plus />
            گروه
          </button>
        </div>
        {n.children.map((child, i) => (
          <div className="flex items-center gap-1" key={i}>
            <div className="min-w-0 flex-1">
              <Builder
                n={child}
                dict={dict}
                depth={depth + 1}
                update={(item) =>
                  update({
                    ...n,
                    children: n.children.map((c, j) => (i === j ? item : c)),
                  })
                }
              />
            </div>
            {n.children.length > 1 && (
              <button
                aria-label="حذف شرط"
                onClick={() =>
                  update({
                    ...n,
                    children: n.children.filter((_, j) => i !== j),
                  })
                }
              >
                <X />
              </button>
            )}
          </div>
        ))}
      </fieldset>
    );
  }
  const key = "predicate" in n ? n.predicate : n.field,
    f = dict[key];
  function change(field: string, operator?: string) {
    if (field === "has_tag")
      return update({ predicate: "has_tag", tag_id: "" });
    if (field === "clicked_campaign")
      return update({ predicate: field, campaign_id: "" });
    if (field === "not_sent_sms_in_last_days")
      return update({ predicate: field, days: 7 });
    const info = dict[field],
      op = operator ?? operators(info, field)[0];
    update({
      field,
      operator: op,
      value: op === "EXISTS" || info.kind === "BOOLEAN" ? "true" : "",
    });
  }
  const choices =
    "field" in n && (n.operator === "EXISTS" || f?.kind === "BOOLEAN")
      ? { true: "بله", false: "خیر" }
      : f?.options;
  return (
    <div className="tools">
      <select
        aria-label="فیلد"
        value={key}
        onChange={(e) => change(e.target.value)}
      >
        {!f && <option value={key}>ویژگی غیرفعال</option>}
        {Object.entries(dict).map(([k, v]) => (
          <option key={k} value={k}>
            {v.label}
          </option>
        ))}
        <option disabled title="رابط سرور هنوز این شرط را نمی‌پذیرد">
          برچسب · غیرفعال
        </option>
      </select>
      {"predicate" in n ? (
        n.predicate === "has_tag" ? (
          <select
            aria-label="برچسب شرط"
            value={n.tag_id}
            onChange={(e) => update({ ...n, tag_id: e.target.value })}
          >
            <option value="">انتخاب برچسب</option>
            {Object.entries(dict.has_tag.options ?? {}).map(([id, name]) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        ) : n.predicate === "clicked_campaign" ? (
          <input
            dir="ltr"
            aria-label="شناسه کمپین"
            placeholder="شناسه کمپین"
            value={n.campaign_id}
            onChange={(e) => update({ ...n, campaign_id: e.target.value })}
          />
        ) : (
          <input
            aria-label="تعداد روز"
            type="number"
            min={1}
            max={365}
            value={n.days}
            onChange={(e) => update({ ...n, days: Number(e.target.value) })}
          />
        )
      ) : (
        f && (
          <>
            <select
              aria-label="عملگر"
              value={n.operator}
              onChange={(e) => change(key, e.target.value)}
            >
              {operators(f, key).map((op) => (
                <option key={op} value={op}>
                  {ops[op]}
                </option>
              ))}
            </select>
            {choices && !["IN", "NOT_IN"].includes(n.operator) ? (
              <select
                aria-label="مقدار"
                value={String(n.value)}
                onChange={(e) => update({ ...n, value: e.target.value })}
              >
                <option value="">انتخاب</option>
                <Options items={choices} />
              </select>
            ) : (
              <input
                aria-label="مقدار"
                placeholder={
                  ["IN", "NOT_IN", "BETWEEN"].includes(n.operator)
                    ? "مقادیر با ویرگول"
                    : "مقدار"
                }
                type={
                  f.kind === "DATE" &&
                  !["IN", "NOT_IN", "BETWEEN"].includes(n.operator)
                    ? "date"
                    : "text"
                }
                value={String(n.value)}
                onChange={(e) => update({ ...n, value: e.target.value })}
              />
            )}
          </>
        )
      )}
    </div>
  );
}
export function Segments() {
  const business = useBusiness(),
    attrs = useAttributes(),
    q = useRows<Saved>("/segments");
  const [editing, set] = useState<Saved>(),
    [tree, change] = useState<Node>(group),
    [name, input] = useState("");
  const { provinces, cities, message } = useGeo();
  const dict = fields(attrs.data ?? [], provinces, cities);
  const tags = useRows<{ tag_id: string; label_fa: string }>("/tags");
  dict.has_tag.options = Object.fromEntries(
    (tags.data ?? []).map((t) => [t.tag_id, t.label_fa]),
  );
  let ast: Node | undefined;
  try {
    ast = serialize(tree, dict);
  } catch {
    ast = undefined;
  }
  const preview = useMutation({
    mutationFn: (filter_ast: Node) =>
      api<Counts>("/segments/preview", "POST", {
        filter_ast,
        business_id: business || undefined,
      }),
  });
  const stale =
    !!preview.data && JSON.stringify(preview.variables) !== JSON.stringify(ast);
  function load(s?: Saved) {
    set(s);
    input(s?.name ?? "");
    change(s?.filter_ast ?? group());
    preview.reset();
  }
  const save = useWrite(() => load());
  return (
    <>
      <div className="bar">
        <h1>گروه‌های مخاطب</h1>
        <button onClick={() => load()}>
          <Plus />
          گروه جدید
        </button>
      </div>
      <section>
        {message && <small role="status">{message}</small>}
        <ErrorBox error={tags.error} />
        <State q={attrs}>
          <Builder n={tree} update={change} dict={dict} />
          {!ast && (
            <small className="danger">
              مقدار، نوع شرط یا محدودیت گروه را بررسی کنید.
            </small>
          )}
          <div className="tools">
            <button
              className="primary"
              disabled={!ast || preview.isPending}
              onClick={() => ast && preview.mutate(ast)}
            >
              پیش‌نمایش مخاطبان
            </button>
            <input
              aria-label="نام گروه"
              placeholder="نام گروه"
              maxLength={120}
              value={name}
              onChange={(e) => input(e.target.value)}
            />
            <button
              disabled={!name.trim() || !ast || save.isPending}
              onClick={async () =>
                save.mutate({
                  method: editing ? "PATCH" : "POST",
                  path: editing
                    ? "/segments/" + editing.segment_id
                    : "/segments",
                  body: { name: name.trim(), filter_ast: ast },
                  etag: editing
                    ? await tag(editing.segment_id, editing)
                    : undefined,
                })
              }
            >
              {editing ? "به‌روزرسانی" : "ذخیره گروه"}
            </button>
          </div>
          <ErrorBox error={save.error} />
        </State>
      </section>
      <ErrorBox
        error={preview.error}
        retry={() => ast && preview.mutate(ast)}
      />
      {stale && <span className="badge">نتیجه قبلی · نیاز به بازخوانی</span>}
      <div className="kpis" aria-live="polite">
        {Object.entries(stats).map(([k, label]) => (
          <article key={k}>
            <span className="muted">{label}</span>
            <b className="tabular-nums">
              {preview.isPending
                ? "…"
                : (preview.data?.[k as keyof Counts]?.toLocaleString("fa") ??
                  "—")}
            </b>
          </article>
        ))}
      </div>
      {preview.data?.matched_total === 0 && !stale && (
        <p>مخاطبی با این شرایط پیدا نشد.</p>
      )}
      <section>
        <h2>گروه‌های ذخیره‌شده</h2>
        <State q={q} empty={!q.data?.length}>
          {q.data?.map((s) => (
            <div className="bar" key={s.segment_id}>
              <span>
                {s.name} · نسخه {s.segment_version}
              </span>
              <button onClick={() => load(s)}>ویرایش</button>
            </div>
          ))}
        </State>
      </section>
    </>
  );
}
