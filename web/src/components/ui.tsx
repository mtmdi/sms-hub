import { useEffect, useRef, type ReactNode } from "react";
import { X, Inbox, RefreshCw } from "lucide-react";
import { ApiError } from "../api/client";
export function ErrorBox({
  error,
  retry,
}: {
  error: unknown;
  retry?: () => void;
}) {
  if (!error) return null;
  return (
    <div role="alert">
      {error instanceof ApiError ? (
        <>
          {error.message} <bdi>{error.problem.error_code}</bdi>
        </>
      ) : (
        "ارتباط برقرار نشد."
      )}
      {retry && (
        <button type="button" onClick={retry}>
          <RefreshCw />
          تلاش دوباره
        </button>
      )}
    </div>
  );
}
export function State({
  q,
  empty,
  children,
  action,
}: {
  q: { isPending: boolean; error: unknown; refetch: () => unknown };
  empty?: boolean;
  children: ReactNode;
  action?: ReactNode;
}) {
  if (q.isPending)
    return <div className="skeleton" role="status" aria-label="بارگیری" />;
  if (q.error) return <ErrorBox error={q.error} retry={q.refetch} />;
  return empty ? (
    <div className="empty">
      <Inbox />
      موردی پیدا نشد
      {action ?? <button onClick={() => q.refetch()}>بازخوانی</button>}
    </div>
  ) : (
    children
  );
}
export function Drawer({
  title,
  close,
  children,
}: {
  title: string;
  close: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current!;
    d.showModal();
    return () => d.close();
  }, []);
  return (
    <dialog ref={ref} aria-label={title} onCancel={close}>
      <div className="bar">
        <h2>{title}</h2>
        <button aria-label="بستن" onClick={close}>
          <X />
        </button>
      </div>
      {children}
    </dialog>
  );
}
export function Options({ items }: { items: Record<string, string> }) {
  return Object.entries(items).map(([k, v]) => (
    <option key={k} value={k}>
      {v}
    </option>
  ));
}
export function Pager({
  stack,
  set,
  next,
}: {
  stack: string[];
  set: (a: string[]) => void;
  next?: string | null;
}) {
  return (
    <footer>
      <button disabled={!stack.length} onClick={() => set(stack.slice(0, -1))}>
        قبلی
      </button>
      <span>{(stack.length + 1).toLocaleString("fa")}</span>
      <button disabled={!next} onClick={() => next && set([...stack, next])}>
        بعدی
      </button>
    </footer>
  );
}
