import { useEffect, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api, all, sessionKey, useRows, versioned } from "../../api/client";
import { Drawer, ErrorBox, State, Options } from "../../components/ui";
const root = "/ocr/batches";
type Batch = {
  batch_id: string;
  status: string;
  source_image_count: number;
  staged_row_count: number;
  review_revision: number;
  purged_at?: string;
  duplicate_image_warnings?: unknown[];
};
type Template = {
  template_id: string;
  template_key: string;
  name_fa: string;
  template_version: number;
};
export type Row = {
  staged_contact_id: string;
  source_image_id: string;
  source_row_index: number;
  normalized: {
    phone_e164?: string;
    custom_attributes?: { national_code?: string };
    first_name?: string;
    last_name?: string;
  };
  raw_extracted_payload: { raw_phone?: string };
  field_confidence: Record<string, number>;
  validation_errors: { field: string; code: string }[];
  row_classification: string;
  approval_decision: string;
  conflict_diff?: {
    field: string;
    current_value: unknown;
    staged_value: unknown;
  }[];
};
const mime = [
  "image/jpeg",
  "image/png",
  "image/webp",
  "image/heic",
  "image/heif",
];
const policies = {
  SKIP_EXISTING: "نادیده گرفتن موجود",
  FILL_EMPTY_ONLY: "تکمیل مقادیر خالی",
  OVERWRITE_WITH_NEW: "جایگزینی با داده جدید",
};
const classes: Record<string, string> = {
  NEW: "جدید",
  INVALID: "نامعتبر",
  IN_BATCH_DUPLICATE: "تکرار در دسته",
  EXACT_DUPLICATE: "تکرار کامل",
  CONFLICT_UPDATE: "تعارض با مخاطب",
};
const states: Record<string, string> = {
  UPLOADED: "بارگذاری شد",
  QUEUED: "در صف",
  PREPROCESSING: "پیش‌پردازش",
  EXTRACTING: "استخراج",
  READY_FOR_REVIEW: "آماده بررسی",
  COMMITTING: "در حال ثبت",
  COMPLETED: "ثبت شد",
  CANCELLED: "لغو شد",
  FAILED: "ناموفق",
};
function Upload({
  done,
  close,
}: {
  done: (id: string) => void;
  close: () => void;
}) {
  const q = useRows<Template>("/ocr/templates");
  const [files, set] = useState<File[]>([]),
    [id, select] = useState(""),
    [key, reset] = useState(() => crypto.randomUUID());
  const valid =
    files.length > 0 &&
    files.length <= 10 &&
    files.every(
      (f) => mime.includes(f.type) && f.size > 0 && f.size <= 10 * 2 ** 20,
    ) &&
    files.reduce((n, f) => n + f.size, 0) <= 50 * 2 ** 20;
  const upload = useMutation({
    mutationFn: () => {
      const data = new FormData();
      data.set("template_id", id);
      files.forEach((f) => data.append("images", f));
      return api<Batch>(root, "POST", data, undefined, key);
    },
    onSuccess: (b) => done(b.batch_id),
  });
  function choose(list: FileList) {
    set(Array.from(list));
    reset(crypto.randomUUID());
  }
  return (
    <Drawer title="ورود تصاویر" close={close}>
      <State q={q} empty={!q.data?.length}>
        <fieldset disabled={upload.isPending}>
          <label>
            قالب
            <select
              value={id}
              onChange={(e) => {
                select(e.target.value);
                reset(crypto.randomUUID());
              }}
            >
              <option value="">انتخاب قالب</option>
              {q.data?.map((t) => (
                <option key={t.template_id} value={t.template_id}>
                  {t.name_fa} · {t.template_key} v{t.template_version}
                </option>
              ))}
            </select>
          </label>
          <label
            className="drop"
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              if (!upload.isPending) choose(e.dataTransfer.files);
            }}
          >
            تصاویر را اینجا رها کنید یا انتخاب کنید
            <input
              type="file"
              multiple
              accept={mime.join(",")}
              onChange={(e) => e.target.files && choose(e.target.files)}
            />
            <small>حداکثر ۱۰ تصویر، هر تصویر ۱۰ و مجموع ۵۰ مگابایت</small>
          </label>
          {files.map((f, i) => (
            <div key={i}>
              <bdi>{f.name}</bdi> · {(f.size / 1024).toFixed(1)} KB
            </div>
          ))}
          {!!files.length && !valid && (
            <p role="alert">نوع، تعداد یا اندازه مجاز نیست.</p>
          )}
          <ErrorBox error={upload.error} />
          <button
            className="primary"
            disabled={!valid || !id}
            onClick={() => upload.mutate()}
          >
            بارگذاری
          </button>
        </fieldset>
      </State>
    </Drawer>
  );
}
function Viewer({ path }: { path: string }) {
  const [url, set] = useState(""),
    [zoom, Z] = useState(100),
    [angle, R] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let object = "";
    void fetch("/api/v1" + path, {
      headers: {
        Authorization: "Bearer " + sessionStorage.getItem(sessionKey),
      },
      cache: "no-store",
      redirect: "error",
      signal: controller.signal,
    })
      .then(async (r) => {
        if (
          !r.ok ||
          !/^image\/(jpeg|png|webp)$/.test(r.headers.get("content-type") ?? "")
        )
          throw Error();
        const blob = await r.blob();
        if (!controller.signal.aborted) {
          object = URL.createObjectURL(blob);
          set(object);
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) set("missing");
      });
    return () => {
      controller.abort();
      if (object) URL.revokeObjectURL(object);
    };
  }, [path]);
  if (!url || url === "missing")
    return (
      <p>{url ? "تصویر در دسترس نیست یا پاک شده است." : "دریافت تصویر…"}</p>
    );
  return (
    <>
      <div className="tools">
        <button disabled={zoom <= 50} onClick={() => Z(zoom - 25)}>
          −
        </button>
        {zoom}%
        <button disabled={zoom >= 200} onClick={() => Z(zoom + 25)}>
          +
        </button>
        <button
          onClick={() => {
            Z(100);
            R(0);
          }}
        >
          عرض کامل
        </button>
        <button onClick={() => R((angle + 90) % 360)}>چرخش ۹۰°</button>
      </div>
      <div className="photo" dir="ltr">
        <img
          alt="تصویر مبدأ"
          src={url}
          onError={() => set("missing")}
          style={{
            width: zoom + "%",
            maxWidth: "none",
            transformOrigin: "top left",
            transform: [
              "",
              "rotate(90deg) translateY(-100%)",
              "rotate(180deg) translate(-100%,-100%)",
              "rotate(270deg) translateX(-100%)",
            ][angle / 90],
          }}
        />
      </div>
    </>
  );
}
const invalid = (r: Row) =>
  r.validation_errors.some((e) => e.code === "INVALID_PHONE");
const low = (r: Row) => Object.values(r.field_confidence).some((c) => c < 0.85);
const duplicate = (r: Row) =>
  ["IN_BATCH_DUPLICATE", "EXACT_DUPLICATE", "CONFLICT_UPDATE"].includes(
    r.row_classification,
  );
const filters: [string, (r: Row) => boolean][] = [
  ["همه", () => true],
  ["بازبینی زیر ۰٫۸۵", low],
  ["شماره نامعتبر", invalid],
  ["تکراری", duplicate],
  ["جدید", (r) => r.row_classification === "NEW"],
];
export function totals(rows: Row[], policy: string) {
  const t = { fresh: 0, update: 0, invalid: 0, skip: 0, pending: 0 };
  for (const r of rows) {
    if (r.approval_decision === "REJECTED") {
      t.invalid++;
      continue;
    }
    if (
      r.approval_decision !== "APPROVED" ||
      ["INVALID", "IN_BATCH_DUPLICATE"].includes(r.row_classification) ||
      invalid(r)
    ) {
      t.pending++;
      continue;
    }
    if (r.row_classification === "NEW") t.fresh++;
    else if (
      r.row_classification === "CONFLICT_UPDATE" &&
      policy !== "SKIP_EXISTING" &&
      (policy === "OVERWRITE_WITH_NEW" ||
        r.conflict_diff?.some((d) => !d.current_value && d.staged_value))
    )
      t.update++;
    else t.skip++;
  }
  return t;
}
function ReviewRow({
  r,
  save,
  focus,
}: {
  r: Row;
  save: (decision: string, edits?: Record<string, string>) => void;
  focus: () => void;
}) {
  const [editing, edit] = useState(false),
    [changes, set] = useState<Record<string, string>>({});
  const fields: Record<string, string> = {
    phone_e164:
      r.normalized.phone_e164 ?? r.raw_extracted_payload.raw_phone ?? "",
    "custom.national_code": r.normalized.custom_attributes?.national_code ?? "",
    first_name: r.normalized.first_name ?? "",
    last_name: r.normalized.last_name ?? "",
  };
  const ok = /^(?:\+98|0)?9\d{9}$/.test(
    changes.phone_e164 ?? fields.phone_e164,
  );
  return (
    <tr
      className={low(r) ? "warm" : ""}
      title={Object.entries(r.field_confidence)
        .map(([k, v]) => k + " " + v)
        .join(" · ")}
    >
      <td>
        <button onClick={focus}>{r.source_row_index + 1}</button>
      </td>
      {Object.entries(fields).map(([k, v], i) => (
        <td key={k} dir={i < 2 ? "ltr" : "rtl"} className="tabular-nums">
          {editing ? (
            <input
              aria-label={k}
              value={changes[k] ?? v}
              onChange={(e) => set({ ...changes, [k]: e.target.value })}
            />
          ) : (
            v || "—"
          )}
          {!i && (editing ? !ok : invalid(r)) && (
            <span className="invalid">شماره نامعتبر</span>
          )}
        </td>
      ))}
      <td>
        {classes[r.row_classification]} ·{" "}
        {r.approval_decision === "APPROVED"
          ? "تأیید"
          : r.approval_decision === "REJECTED"
            ? "رد"
            : "در انتظار"}
        {r.validation_errors.map((e, i) => (
          <small key={i}>
            {e.field} · {e.code}
          </small>
        ))}
      </td>
      <td>
        <div className="tools">
          {editing ? (
            <>
              <button disabled={!ok} onClick={() => save("PENDING", changes)}>
                ذخیره
              </button>
              <button
                onClick={() => {
                  set({});
                  edit(false);
                }}
              >
                انصراف
              </button>
            </>
          ) : (
            <>
              <button onClick={() => edit(true)}>اصلاح</button>
              <button
                disabled={
                  invalid(r) ||
                  ["INVALID", "IN_BATCH_DUPLICATE"].includes(
                    r.row_classification,
                  )
                }
                onClick={() => save("APPROVED")}
              >
                تأیید
              </button>
              <button onClick={() => save("REJECTED")}>رد</button>
            </>
          )}
        </div>
      </td>
    </tr>
  );
}
export function Review({
  batch,
  etag,
  refresh,
}: {
  batch: Batch;
  etag: string;
  refresh: () => Promise<unknown>;
}) {
  const path = root + "/" + batch.batch_id;
  const q = useQuery({
    queryKey: [path, "rows", etag],
    queryFn: () => all<Row>(path + "/staged-contacts"),
    gcTime: 0,
  });
  const rows = q.data ?? [],
    images = Array.from(new Set(rows.map((r) => r.source_image_id)));
  const [image, choose] = useState(""),
    [filter, set] = useState(0),
    [policy, P] = useState("SKIP_EXISTING"),
    [confirm, ask] = useState(false);
  const selected = image || images[0],
    t = totals(rows, policy);
  const write = useMutation({
    mutationFn: async ({ row, body }: { row?: string; body: object }) => {
      await api(
        path + (row ? "/staged-contacts/" + row : "/commit"),
        row ? "PATCH" : "POST",
        { review_revision: batch.review_revision, ...body },
        etag,
      );
    },
    onSuccess: async () => {
      ask(false);
      await refresh();
    },
  });
  const summary = (
    <p>
      جدید {t.fresh} · به‌روزرسانی {t.update} · ردشده {t.invalid} · نادیده{" "}
      {t.skip} · بازبینی {t.pending}
    </p>
  );
  return (
    <State q={q} empty={!rows.length}>
      <div className="review">
        <article>
          <div className="tools">
            {images.map((id, i) => (
              <button
                key={id}
                aria-pressed={selected === id}
                onClick={() => choose(id)}
              >
                تصویر {i + 1}
              </button>
            ))}
          </div>
          {selected && (
            <Viewer key={selected} path={path + "/images/" + selected} />
          )}
        </article>
        <fieldset disabled={write.isPending || !etag}>
          <div className="tools">
            {filters.map(([name], i) => (
              <button
                key={name}
                aria-pressed={filter === i}
                onClick={() => set(i)}
              >
                {name} {rows.filter(filters[i][1]).length}
              </button>
            ))}
          </div>
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  {[
                    "ردیف",
                    "موبایل",
                    "کد ملی",
                    "نام",
                    "نام خانوادگی",
                    "وضعیت",
                    "تصمیم",
                  ].map((v) => (
                    <th key={v}>{v}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows.filter(filters[filter][1]).map((r) => (
                  <ReviewRow
                    key={r.staged_contact_id}
                    r={r}
                    focus={() => choose(r.source_image_id)}
                    save={(approval_decision, reviewer_edits) =>
                      write.mutate({
                        row: r.staged_contact_id,
                        body: { approval_decision, reviewer_edits },
                      })
                    }
                  />
                ))}
              </tbody>
            </table>
          </div>
        </fieldset>
      </div>
      <label>
        ادغام
        <select value={policy} onChange={(e) => P(e.target.value)}>
          <Options items={policies} />
        </select>
      </label>
      {summary}
      <ErrorBox error={write.error} retry={refresh} />
      <button
        className="primary"
        disabled={
          !etag ||
          !!t.pending ||
          !rows.length ||
          rows.length !== batch.staged_row_count ||
          write.isPending ||
          q.isFetching
        }
        onClick={() => ask(true)}
      >
        ثبت دسته
      </button>
      {confirm && (
        <Drawer title="ثبت در مخاطبان" close={() => ask(false)}>
          {summary}
          <p>
            {policies[policy as keyof typeof policies]} · پس از ثبت تصویر پاک
            می‌شود.
          </p>
          <ErrorBox error={write.error} />
          <button
            className="primary"
            disabled={write.isPending}
            onClick={() => write.mutate({ body: { merge_policy: policy } })}
          >
            تأیید نهایی
          </button>
        </Drawer>
      )}
    </State>
  );
}
function BatchPanel({ id }: { id: string }) {
  const path = root + "/" + id;
  const q = useQuery({
    queryKey: [path],
    queryFn: () => versioned<Batch>(path),
    refetchInterval: (q) =>
      (["CANCELLED", "FAILED", "COMPLETED"].includes(
        q.state.data?.data.status ?? "",
      ) &&
        !q.state.data?.data.purged_at) ||
      [
        "UPLOADED",
        "QUEUED",
        "PREPROCESSING",
        "EXTRACTING",
        "COMMITTING",
      ].includes(q.state.data?.data.status ?? "")
        ? 4000
        : false,
  });
  const cache = useQueryClient();
  const cancel = useMutation({
    mutationFn: () => api<Batch>(path + "/cancel", "POST", {}, q.data!.etag),
    onSuccess: async () => {
      await Promise.all([
        q.refetch(),
        cache.invalidateQueries({ queryKey: [root] }),
      ]);
    },
  });
  const b = q.data?.data;
  return (
    <State q={q}>
      {b && (
        <>
          <div className="bar">
            <span className="badge">{states[b.status]}</span>
            {[
              "UPLOADED",
              "QUEUED",
              "PREPROCESSING",
              "EXTRACTING",
              "READY_FOR_REVIEW",
            ].includes(b.status) && (
              <button
                disabled={!q.data?.etag || cancel.isPending}
                onClick={() => {
                  if (confirm("دسته لغو و تصاویر حذف شوند؟")) cancel.mutate();
                }}
              >
                لغو دسته
              </button>
            )}
            <ErrorBox error={cancel.error} />
            {b.source_image_count} تصویر · {b.staged_row_count} ردیف
            <button onClick={() => q.refetch()}>بازخوانی</button>
          </div>
          {!!b.duplicate_image_warnings?.length && (
            <p role="alert">تصویر تکراری در دسته وجود دارد.</p>
          )}
          {b.purged_at ? (
            <p>تصویر پاک شد</p>
          ) : b.status === "READY_FOR_REVIEW" ? (
            <Review
              key={q.data?.etag}
              batch={b}
              etag={q.data?.etag ?? ""}
              refresh={q.refetch}
            />
          ) : (
            ["COMPLETED", "FAILED", "CANCELLED"].includes(b.status) && (
              <p>تصویر در دسترس نیست. زمان حذف گزارش نشده است.</p>
            )
          )}
        </>
      )}
    </State>
  );
}
export function Ocr() {
  const history = useRows<Batch>(root);

  const [id, set] = useState(""),
    [upload, show] = useState(false);
  function open(id: string) {
    void history.refetch();
    set(id);
    show(false);
  }
  return (
    <section>
      <div className="bar">
        <h1>بررسی تصاویر</h1>
        <button className="primary" onClick={() => show(true)}>
          دسته جدید
        </button>
      </div>
      <details>
        <summary>تاریخچه دسته‌ها</summary>
        <State q={history} empty={!history.data?.length}>
          {history.data?.map((x) => (
            <button key={x.batch_id} onClick={() => open(x.batch_id)}>
              <bdi>{x.batch_id}</bdi> · {states[x.status]} ·{" "}
              {x.staged_row_count} ردیف ·{" "}
              {x.purged_at
                ? new Date(x.purged_at).toLocaleString("fa-IR")
                : "—"}
            </button>
          ))}
        </State>
      </details>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          open(String(new FormData(e.currentTarget).get("batch")));
        }}
      >
        <div className="tools">
          <input
            name="batch"
            dir="ltr"
            required
            pattern="[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-7[0-9a-fA-F]{3}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}"
            placeholder="شناسه دسته"
          />
          <button>باز کردن</button>
        </div>
      </form>
      {id ? (
        <BatchPanel key={id} id={id} />
      ) : (
        <p className="empty">برای مشاهده جزئیات یک دسته را باز کنید.</p>
      )}
      {upload && <Upload done={open} close={() => show(false)} />}
    </section>
  );
}
