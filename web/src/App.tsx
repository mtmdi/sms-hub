import { Navigate, Routes, Route } from "react-router-dom";
import { Session, useSession } from "./auth/Session";
import { Shell } from "./app/Shell";
import { Businesses, Workspace } from "./features/businesses/Businesses";
import { Contacts } from "./features/crm/Contacts";
import { Attributes } from "./features/crm/Attributes";
import { Tags } from "./features/crm/Tags";
import { Segments } from "./features/segments/Segments";
function Protected() {
  const { admin, contacts, segments } = useSession();
  return (
    <Shell>
      <Routes>
        {admin && (
          <>
            <Route path="/businesses" element={<Businesses />} />
            <Route path="/businesses/:id" element={<Workspace />} />
          </>
        )}
        {contacts && (
          <>
            <Route path="/contacts" element={<Contacts />} />
            <Route path="/tags" element={<Tags />} />
          </>
        )}
        {segments && (
          <>
            <Route path="/attributes" element={<Attributes />} />
            <Route path="/segments" element={<Segments />} />
          </>
        )}
        {Object.entries({
          campaigns: "کمپین‌ها",
          ocr: "ورود با OCR",
          otp: "درگاه OTP",
          analytics: "تحلیل کلیک و هزینه",
        }).map(([path, label]) => (
          <Route
            key={path}
            path={"/" + path}
            element={
              <section className="empty">
                <h1>{label}</h1>برنامه‌ریزی برای مرحله{" "}
                {path === "analytics" ? "۳" : "۲"}
              </section>
            }
          />
        ))}
        <Route
          path="*"
          element={
            <Navigate
              replace
              to={
                contacts ? "/contacts" : segments ? "/segments" : "/analytics"
              }
            />
          }
        />
      </Routes>
    </Shell>
  );
}
export default function App() {
  return (
    <Session>
      <Protected />
    </Session>
  );
}
