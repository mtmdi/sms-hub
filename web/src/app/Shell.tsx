import {
  useState,
  useEffect,
  createContext,
  useContext,
  type ReactNode,
} from "react";
import { NavLink } from "react-router-dom";
import {
  MessageSquareText,
  Building2,
  Users,
  Tags,
  SlidersHorizontal,
  ScanLine,
  ShieldCheck,
  ChartColumn,
  Send,
  Workflow,
  Sun,
  Moon,
  LogOut,
  KeyRound,
  Menu,
} from "lucide-react";
import { useSession, ChangePassword } from "../auth/Session";
import { useRows } from "../api/client";
import { ErrorBox } from "../components/ui";
export const Business = createContext("");
export const useBusiness = () => useContext(Business);
export function Shell({ children }: { children: ReactNode }) {
  const [changing, setChanging] = useState(false);
  const { user, admin, contacts, segments, logout } = useSession();
  const [dark, theme] = useState(() => localStorage.theme === "dark"),
    [open, nav] = useState(false),
    [id, choose] = useState("");
  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    localStorage.theme = dark ? "dark" : "light";
  }, [dark]);
  const canRead =
    admin ||
    segments ||
    user.roles.some((r) => ["ANALYST", "ANALYST_VIEWER"].includes(r));
  const businesses = useRows<{ name_fa: string; business_id: string }>(
    "/businesses",
    { status: "ACTIVE" },
    canRead,
  );
  const links = [
    ["businesses", "کسب‌وکارها", Building2, admin],
    ["contacts", "مخاطبان", Users, contacts],
    ["tags", "برچسب‌ها", Tags, contacts],
    ["attributes", "ویژگی‌ها", SlidersHorizontal, segments],
    ["segments", "گروه‌های مخاطب", Workflow, segments],
    [
      "campaigns",
      "کمپین‌ها",
      Send,
      admin ||
        user.roles.some((r) =>
          ["CAMPAIGN_MANAGER", "ANALYST", "VIEWER"].includes(r),
        ),
    ],
    [
      "ocr",
      "ورود با OCR",
      ScanLine,
      admin || user.roles.includes("CRM_OCR_OPERATOR"),
    ],
    ["otp", "درگاه OTP", ShieldCheck, admin],
    ["analytics", "تحلیل کلیک و هزینه", ChartColumn, true],
  ] as const;
  return (
    <div className="shell">
      <aside className={open ? "shown" : ""}>
        <strong>
          <MessageSquareText />
          پیامک سازمانی
        </strong>
        <nav>
          {links.map(
            ([path, label, Icon, show]) =>
              show && (
                <NavLink key={path} to={"/" + path} onClick={() => nav(false)}>
                  <Icon />
                  {label}
                </NavLink>
              ),
          )}
        </nav>
      </aside>
      {open && (
        <button
          className="shade"
          aria-label="بستن منو"
          onClick={() => nav(false)}
        />
      )}
      <div className="workspace">
        <header>
          <button className="menu" aria-label="منو" onClick={() => nav(!open)}>
            <Menu />
          </button>
          {canRead ? (
            <select
              aria-label="کسب‌وکار فعال"
              value={id}
              onChange={(e) => choose(e.target.value)}
            >
              <option value="">کل مجموعه</option>
              {id && !businesses.data?.some((b) => b.business_id === id) && (
                <option value={id}>انتخاب غیرفعال</option>
              )}
              {businesses.data?.map((b) => (
                <option key={b.business_id} value={b.business_id}>
                  {b.name_fa}
                </option>
              ))}
            </select>
          ) : (
            segments && (
              <input
                aria-label="شناسه کسب‌وکار"
                placeholder="شناسه کسب‌وکار یا خالی برای کل مجموعه"
                value={id}
                onChange={(e) => choose(e.target.value.trim())}
              />
            )
          )}
          <span>{user.display_name}</span>
          <button aria-label="تغییر پوسته" onClick={() => theme(!dark)}>
            {dark ? <Sun /> : <Moon />}
          </button>
          <button
            aria-label="تغییر رمز عبور"
            title="تغییر رمز عبور"
            onClick={() => setChanging(true)}
          >
            <KeyRound />
          </button>
          <button aria-label="خروج" onClick={logout}>
            <LogOut />
          </button>
        </header>
        {changing && <ChangePassword close={() => setChanging(false)} />}
        <main>
          <ErrorBox error={businesses.error} retry={businesses.refetch} />
          <Business.Provider value={id} key={id}>
            {children}
          </Business.Provider>
        </main>
      </div>
    </div>
  );
}
