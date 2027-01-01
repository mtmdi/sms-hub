import { useState } from "react";
import { Plus } from "lucide-react";
import { tag, useRows, useWrite, type Version } from "../../api/client";
import { Drawer, ErrorBox, Options, State } from "../../components/ui";
import { useSession } from "../../auth/Session";
export const types = {
  STRING: "متن",
  NUMBER: "عدد",
  BOOLEAN: "بله یا خیر",
  DATE: "تاریخ",
  ENUM: "تک‌گزینه‌ای",
  STRING_ARRAY: "فهرست متن",
};
export type Attribute = Version & {
  attribute_key: string;
  display_label_fa: string;
  data_type: keyof typeof types;
  enum_options?: string[];
  is_filterable: boolean;
  is_active: boolean;
};
export const split = (s: string) =>
  s
    .split(/[,،]/)
    .map((v) => v.trim())
    .filter(Boolean);
export const useAttributes = () => useRows<Attribute>("/custom-attributes");
export function Attributes() {
  const { admin } = useSession(),
    q = useAttributes();
  const [editing, set] = useState<Attribute | null>();
  const add = admin ? (
    <button className="primary" onClick={() => set(null)}>
      <Plus />
      ویژگی جدید
    </button>
  ) : undefined;
  return (
    <>
      <div className="bar">
        <h1>ویژگی‌های مخاطب</h1>
        {add}
      </div>
      <section>
        <State q={q} empty={!q.data?.length} action={add}>
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  {["عنوان", "کلید", "نوع داده", "فیلتر", "وضعیت", ""].map(
                    (v) => (
                      <th key={v}>{v}</th>
                    ),
                  )}
                </tr>
              </thead>
              <tbody>
                {q.data?.map((a) => (
                  <tr key={a.attribute_key}>
                    <td>{a.display_label_fa}</td>
                    <td dir="ltr">{a.attribute_key}</td>
                    <td>{types[a.data_type]}</td>
                    <td>{a.is_filterable ? "بله" : "خیر"}</td>
                    <td>{a.is_active ? "فعال" : "غیرفعال"}</td>
                    <td>
                      {admin && <button onClick={() => set(a)}>ویرایش</button>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </State>
      </section>
      {editing !== undefined && admin && (
        <Edit a={editing} close={() => set(undefined)} />
      )}
    </>
  );
}
function Edit({ a, close }: { a: Attribute | null; close: () => void }) {
  const [type, set] = useState<string>(a?.data_type ?? "STRING"),
    save = useWrite(close);
  return (
    <Drawer title={a ? "ویرایش ویژگی" : "تعریف ویژگی"} close={close}>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          const f = new FormData(e.currentTarget);
          save.mutate({
            method: a ? "PATCH" : "POST",
            path: "/custom-attributes" + (a ? "/" + a.attribute_key : ""),
            etag: a ? await tag(a.attribute_key, a) : undefined,
            body: {
              ...Object.fromEntries(f),
              is_active: f.has("is_active"),
              is_filterable: f.has("is_filterable"),
              enum_options:
                type === "ENUM"
                  ? split(String(f.get("enum_options")))
                  : undefined,
            },
          });
        }}
      >
        <label>
          عنوان فارسی
          <input
            required
            name="display_label_fa"
            defaultValue={a?.display_label_fa}
          />
        </label>
        <label>
          کلید
          <input
            required
            name="attribute_key"
            dir="ltr"
            pattern="[a-z][a-z0-9_]{0,63}"
            disabled={!!a}
            defaultValue={a?.attribute_key}
          />
        </label>
        <label>
          نوع داده
          <select
            name="data_type"
            disabled={!!a}
            value={type}
            onChange={(e) => set(e.target.value)}
          >
            <Options items={types} />
          </select>
        </label>
        {type === "ENUM" && (
          <label>
            گزینه‌ها با ویرگول
            <input
              required
              name="enum_options"
              defaultValue={a?.enum_options?.join("، ")}
            />
          </label>
        )}
        <label>
          <input
            type="checkbox"
            name="is_active"
            defaultChecked={a?.is_active ?? true}
          />
          فعال
        </label>
        <label>
          <input
            type="checkbox"
            name="is_filterable"
            defaultChecked={a?.is_filterable}
          />
          قابل فیلتر
        </label>
        <ErrorBox error={save.error} />
        <button className="primary" disabled={save.isPending}>
          ذخیره
        </button>
      </form>
    </Drawer>
  );
}
export function Custom({ a, value }: { a: Attribute; value: unknown }) {
  const name = "field." + a.attribute_key,
    defaultValue = Array.isArray(value)
      ? value.join("، ")
      : String(value ?? "");
  return (
    <label>
      {a.display_label_fa}
      {a.data_type === "ENUM" || a.data_type === "BOOLEAN" ? (
        <select {...{ name, defaultValue }}>
          <option value="">—</option>
          {a.data_type === "BOOLEAN" ? (
            <Options items={{ true: "بله", false: "خیر" }} />
          ) : (
            a.enum_options?.map((x) => <option key={x}>{x}</option>)
          )}
        </select>
      ) : (
        <input
          {...{ name, defaultValue }}
          placeholder={
            a.data_type === "STRING_ARRAY" ? "با ویرگول جدا کنید" : ""
          }
          type={
            a.data_type === "DATE"
              ? "date"
              : a.data_type === "NUMBER"
                ? "number"
                : "text"
          }
          step="any"
        />
      )}
    </label>
  );
}
