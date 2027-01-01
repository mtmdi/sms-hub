import { useState } from "react";
import { useRows, useWrite } from "../../api/client";
import { State, ErrorBox } from "../../components/ui";

export type Tag = { tag_id: string; slug: string; label_fa: string };
export const useTags = () => useRows<Tag>("/tags");

export function Tags() {
  const q = useTags(),
    [selected, edit] = useState<Tag>();
  const write = useWrite(() => edit(undefined));
  return (
    <section>
      <h1>برچسب‌ها</h1>
      <form
        key={selected?.tag_id ?? "new"}
        className="tools"
        onSubmit={(e) => {
          e.preventDefault();
          const form = e.currentTarget;
          const f = new FormData(form);
          write.mutate(
            {
              path: "/tags",
              method: "POST",
              body: { slug: f.get("slug"), label_fa: f.get("label_fa") },
            },
            {
              onSuccess: () => {
                if (!selected) form.reset();
              },
            },
          );
        }}
      >
        <input
          required
          aria-label="نام برچسب"
          placeholder="نام برچسب"
          name="label_fa"
          defaultValue={selected?.label_fa}
          maxLength={120}
        />
        <input
          required
          aria-label="کد برچسب"
          placeholder="vip"
          dir="ltr"
          name="slug"
          defaultValue={selected?.slug}
          readOnly={!!selected}
          pattern="[a-z0-9][a-z0-9_\-]{0,63}"
        />
        <button className="primary" disabled={write.isPending}>
          {selected ? "ذخیره" : "افزودن برچسب"}
        </button>
        {selected && (
          <button type="button" onClick={() => edit(undefined)}>
            انصراف
          </button>
        )}
      </form>
      <ErrorBox error={write.error} />
      <State q={q} empty={!q.data?.length}>
        {q.data?.map((t) => (
          <div className="bar" key={t.tag_id}>
            <b>{t.label_fa}</b>
            <bdi>{t.slug}</bdi>
            <button onClick={() => edit(t)}>ویرایش</button>
            <button
              disabled={write.isPending}
              onClick={() => {
                if (confirm("برچسب حذف شود؟"))
                  write.mutate({ method: "DELETE", path: "/tags/" + t.tag_id });
              }}
            >
              حذف
            </button>
          </div>
        ))}
      </State>
    </section>
  );
}
