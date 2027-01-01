import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { MessageSquareText, ArrowLeft } from "lucide-react";
import {
  api,
  sessionKey,
  bindRefresh,
  csrfCookie,
  refreshKey,
} from "../api/client";
import { ErrorBox, State } from "../components/ui";
type User = {
  admin_user_id: string;
  display_name: string;
  roles: string[];
  is_active: boolean;
};
export const permissions = (roles: string[]) => {
  const admin = roles.includes("PLATFORM_ADMIN"),
    contacts =
      admin ||
      roles.includes("CRM_OCR_OPERATOR") ||
      roles.includes("MARKETING_OPERATOR");
  return {
    admin,
    contacts,
    segments: contacts || roles.includes("CAMPAIGN_MANAGER"),
    viewer: roles.includes("ANALYST") || roles.includes("ANALYST_VIEWER"),
  };
};
const Context = createContext({
  user: {} as User,
  logout: () => {},
  ...permissions([]),
});
export const useSession = () => useContext(Context);
export function Session({ children }: { children: ReactNode }) {
  const client = useQueryClient();
  const [signed, set] = useState(() => !!sessionStorage.getItem(sessionKey));
  function logout() {
    const csrf = csrfCookie();
    if (csrf && sessionStorage.getItem(refreshKey) === csrf) {
      void fetch("/api/v1/auth/logout", {
        method: "POST",
        credentials: "same-origin",
        redirect: "error",
        cache: "no-store",
        headers: {
          "X-CSRF-Token": csrf,
          "Idempotency-Key": crypto.randomUUID(),
          "X-Request-Id": crypto.randomUUID(),
        },
      }).catch(() => {});
    }
    sessionStorage.removeItem(sessionKey);
    bindRefresh(false);
    client.clear();
    set(false);
  }
  useEffect(() => {
    window.addEventListener("expired", logout);
    return () => window.removeEventListener("expired", logout);
  });
  const me = useQuery({
    queryKey: ["me"],
    queryFn: () => api<User>("/auth/me"),
    enabled: signed,
    retry: false,
  });
  const login = useMutation({
    mutationFn: async (f: FormData) =>
      String(f.get("jwt") || "").trim() ||
      (
        await api<{ access_token: string }>(
          "/auth/login",
          "POST",
          Object.fromEntries(f),
        )
      ).access_token,
    onSuccess: (jwt, form) => {
      bindRefresh(!form.has("jwt"));
      sessionStorage.setItem(sessionKey, jwt);
      set(true);
    },
  });
  const [manual, toggle] = useState(false);
  if (!signed)
    return (
      <main className="login">
        <section>
          <MessageSquareText size={40} />
          <h1>ورود به پیامک سازمانی</h1>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              login.mutate(new FormData(e.currentTarget));
            }}
          >
            {manual ? (
              <label>
                توکن دسترسی سازمانی
                <input required type="password" dir="ltr" name="jwt" />
              </label>
            ) : (
              <>
                <label>
                  کد ورود سازمانی
                  <input name="code" dir="ltr" required maxLength={2048} />
                </label>
                <label>
                  تأییدکنندهٔ PKCE
                  <input
                    type="password"
                    name="code_verifier"
                    dir="ltr"
                    required
                    minLength={43}
                    maxLength={128}
                  />
                </label>
                <label>
                  نشانی بازگشت
                  <input
                    type="url"
                    name="redirect_uri"
                    dir="ltr"
                    required
                    defaultValue={location.origin + "/"}
                  />
                </label>
              </>
            )}
            <ErrorBox error={login.error} />
            <button className="primary" disabled={login.isPending}>
              ورود
              <ArrowLeft />
            </button>
            <button
              type="button"
              onClick={() => {
                toggle(!manual);
                login.reset();
              }}
            >
              {manual ? "ورود با کد سازمانی" : "ورود با توکن موجود"}
            </button>
          </form>
        </section>
      </main>
    );
  if (!me.data?.is_active)
    return (
      <main>
        <State q={me}>حساب غیرفعال است</State>
        <button onClick={logout}>خروج</button>
      </main>
    );
  return (
    <Context.Provider
      value={{ user: me.data, logout, ...permissions(me.data.roles) }}
    >
      {children}
    </Context.Provider>
  );
}
