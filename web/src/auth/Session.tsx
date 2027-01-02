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
  ApiError,
  sessionKey,
  bindRefresh,
  csrfCookie,
  refreshKey,
} from "../api/client";
import { ErrorBox, State, Drawer } from "../components/ui";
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
    gcTime: 0,
    mutationFn: async (f: FormData) => {
      try {
        return (
          String(f.get("jwt") || "").trim() ||
          (
            await api<{ access_token: string }>(
              "/auth/login",
              "POST",
              Object.fromEntries(f),
            )
          ).access_token
        );
      } finally {
        for (const name of ["password", "jwt", "code_verifier", "code"])
          f.delete(name);
      }
    },
    onSuccess: (jwt) => {
      bindRefresh(mode !== "jwt");
      sessionStorage.setItem(sessionKey, jwt);
      set(true);
    },
  });
  const [mode, setMode] = useState<"password" | "oidc" | "jwt">("password");
  const [visible, show] = useState(false);
  if (!signed)
    return (
      <main className="login">
        <section>
          <MessageSquareText size={40} />
          <h1>ورود به پیامک سازمانی</h1>
          <div className="login-modes" role="group" aria-label="روش ورود">
            {(["password", "oidc", "jwt"] as const).map((value) => (
              <button
                type="button"
                key={value}
                disabled={login.isPending}
                aria-pressed={mode === value}
                onClick={() => {
                  setMode(value);
                  show(false);
                  login.reset();
                }}
              >
                {
                  {
                    password: "ورود با ایمیل و رمز عبور",
                    oidc: "ورود سازمانی (OIDC)",
                    jwt: "ورود با توکن موجود",
                  }[value]
                }
              </button>
            ))}
          </div>
          <form
            key={mode}
            onSubmit={(e) => {
              e.preventDefault();
              login.mutate(new FormData(e.currentTarget));
              show(false);
            }}
          >
            {mode === "password" ? (
              <>
                <label>
                  ایمیل سازمانی
                  <input
                    type="email"
                    required
                    name="email"
                    autoComplete="username"
                    maxLength={254}
                    dir="ltr"
                  />
                </label>
                <label htmlFor="login-password">رمز عبور</label>
                <div className="password-input">
                  <input
                    type={visible ? "text" : "password"}
                    required
                    name="password"
                    id="login-password"
                    dir="ltr"
                    autoComplete="current-password"
                    maxLength={1024}
                  />
                  <button
                    type="button"
                    aria-label={visible ? "پنهان کردن رمز" : "نمایش رمز"}
                    onClick={() => show(!visible)}
                  >
                    {visible ? "پنهان" : "نمایش"}
                  </button>
                </div>
              </>
            ) : mode === "jwt" ? (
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
            {login.error && mode === "password" ? (
              <p role="alert">{message(login.error)}</p>
            ) : (
              <ErrorBox error={login.error} />
            )}
            <button className="primary" disabled={login.isPending}>
              {mode === "password" ? "ورود به سامانه" : "ورود"}
              <ArrowLeft />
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

function message(error: unknown) {
  const status = error instanceof ApiError ? error.problem.status : 0;
  if (status === 401) return "ایمیل یا رمز عبور نادرست است";
  if (status === 429)
    return "تعداد درخواست‌ها زیاد است. کمی بعد دوباره تلاش کنید.";
  if (status === 422)
    return "رمز تازه باید حداقل ۱۲ نویسه و متفاوت از رمز فعلی باشد.";
  return "درخواست انجام نشد. دوباره تلاش کنید.";
}

export function ChangePassword({ close }: { close: () => void }) {
  const { logout } = useSession();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <Drawer
      title="تغییر رمز عبور"
      close={() => {
        if (!busy) close();
      }}
    >
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          const form = e.currentTarget;
          const data = new FormData(form);
          const current = String(data.get("current_password"));
          const next = String(data.get("new_password"));
          if (Array.from(next).length < 12 || current === next) {
            setError("رمز تازه باید حداقل ۱۲ نویسه و متفاوت از رمز فعلی باشد.");
            return;
          }
          if (next !== data.get("confirm")) {
            setError("تکرار رمز عبور یکسان نیست.");
            return;
          }
          setBusy(true);
          setError("");
          try {
            await api("/auth/change-password", "POST", {
              current_password: current,
              new_password: next,
            });
            form.reset();
            logout();
          } catch (e) {
            setError(
              e instanceof ApiError && e.problem.status === 401
                ? "رمز عبور فعلی نادرست است"
                : message(e),
            );
          } finally {
            setBusy(false);
          }
        }}
      >
        <p>پس از تغییر رمز، دوباره وارد سامانه شوید.</p>
        <label>
          رمز عبور فعلی
          <input
            type="password"
            dir="ltr"
            required
            autoComplete="current-password"
            name="current_password"
          />
        </label>
        <label>
          رمز عبور جدید
          <input
            type="password"
            dir="ltr"
            required
            maxLength={1024}
            autoComplete="new-password"
            name="new_password"
          />
        </label>
        <label>
          تکرار رمز عبور جدید
          <input
            type="password"
            dir="ltr"
            required
            maxLength={1024}
            autoComplete="new-password"
            name="confirm"
          />
        </label>
        {error && <p role="alert">{error}</p>}
        <button className="primary" disabled={busy}>
          ذخیره رمز جدید
        </button>
      </form>
    </Drawer>
  );
}
