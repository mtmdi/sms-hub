import { useState } from "react";
import { useSession } from "../../auth/Session";
type Labels = Record<string, string[]>;
export function useTags() {
  const key = "labels:" + useSession().user.admin_user_id;
  const [tags, set] = useState<Labels>(() =>
    JSON.parse(sessionStorage.getItem(key) ?? "{}"),
  );
  function save(next: Labels) {
    sessionStorage.setItem(key, JSON.stringify(next));
    set(next);
  }
  function toggle(name: string, id: string) {
    const ids = tags[name];
    save({
      ...tags,
      [name]: ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id],
    });
  }
  return { tags, save, toggle };
}
export function Tags() {
  const { tags, save } = useTags(),
    [name, set] = useState(""),
    [old, edit] = useState("");
  return (
    <>
      <div className="bar">
        <h1>برچسب‌ها</h1>
        <span
          className="badge"
          title="اتصال به مخاطب از فهرست مخاطبان انجام می‌شود. برچسب‌ها با بسته شدن زبانه پاک می‌شوند."
        >
          محلی · فقط همین زبانه
        </span>
      </div>
      <section>
        <form
          className="tools"
          onSubmit={(e) => {
            e.preventDefault();
            const next = { ...tags, [name.trim()]: tags[old] ?? [] };
            if (old) delete next[old];
            save(next);
            edit("");
            set("");
          }}
        >
          <input
            aria-label="نام برچسب"
            placeholder="نام برچسب"
            maxLength={64}
            value={name}
            onChange={(e) => set(e.target.value)}
          />
          <button
            className="primary"
            disabled={!name.trim() || name.trim() in tags}
          >
            {old ? "ذخیره" : "افزودن برچسب"}
          </button>
          {old && (
            <button
              type="button"
              onClick={() => {
                set("");
                edit("");
              }}
            >
              انصراف
            </button>
          )}
        </form>
        {!Object.keys(tags).length && (
          <div className="empty">هنوز برچسبی نساخته‌اید.</div>
        )}
        {Object.entries(tags).map(([label, ids]) => (
          <div key={label} className="bar">
            <b>
              {label} · {ids.length.toLocaleString("fa")}
            </b>
            <div className="tools">
              <button
                onClick={() => {
                  set(label);
                  edit(label);
                }}
              >
                ویرایش
              </button>
              <button
                disabled={!!old}
                onClick={() => {
                  if (confirm("برچسب حذف شود؟")) {
                    const copy = { ...tags };
                    delete copy[label];
                    save(copy);
                  }
                }}
              >
                حذف
              </button>
            </div>
          </div>
        ))}
      </section>
    </>
  );
}
