import { Navigate, Routes, Route } from "react-router-dom";
import { Session, useSession } from "./auth/Session";
import { Shell } from "./app/Shell";
import { Businesses, Workspace } from "./features/businesses/Businesses";
import { Contacts } from "./features/crm/Contacts";
import { Attributes } from "./features/crm/Attributes";
import { Tags } from "./features/crm/Tags";
import { Segments } from "./features/segments/Segments";
import { Campaigns } from "./features/campaigns/Campaigns";
import { Ocr } from "./features/ocr/Ocr";
import { Otp } from "./features/otp/Otp";
function Protected() {
  const { user, admin, contacts, segments } = useSession();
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
        {(admin ||
          user.roles.some((r) =>
            ["CAMPAIGN_MANAGER", "ANALYST", "VIEWER"].includes(r),
          )) && <Route path="/campaigns" element={<Campaigns />} />}
        {(admin || user.roles.includes("CRM_OCR_OPERATOR")) && (
          <Route path="/ocr" element={<Ocr />} />
        )}
        {admin && <Route path="/otp" element={<Otp />} />}
        <Route
          path="/analytics"
          element={
            <section className="empty">
              <h1>تحلیل کلیک و هزینه</h1>برنامه‌ریزی برای مرحله ۳
            </section>
          }
        />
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
