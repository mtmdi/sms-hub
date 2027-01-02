import { it, expect, vi, afterEach, beforeEach } from "vitest";
import {
  cleanup,
  render,
  screen,
  fireEvent,
  waitFor,
} from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Businesses, Domains, Lines } from "../features/businesses/Businesses";
import { Business } from "./Shell";
import { Contacts, ContactForm } from "../features/crm/Contacts";
import { Segments } from "../features/segments/Segments";
import { Session, ChangePassword } from "../auth/Session";
import { sessionKey } from "../api/client";
const mock = vi.fn<(path: string, opts: RequestInit) => Promise<Response>>();
beforeEach(() => {
  vi.stubGlobal("fetch", mock);
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  mock.mockReset();
  sessionStorage.clear();
});
function mount(node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <Business.Provider value="brand">{node}</Business.Provider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
const page = (data: unknown[]) =>
  Response.json({ data, meta: { next_cursor: null, has_more: false } });
const click = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));
it("exchanges PKCE and hydrates before showing protected content", async () => {
  mock.mockImplementation(async (path) =>
    Response.json(
      path.endsWith("login")
        ? { access_token: "sample" }
        : { roles: ["PLATFORM_ADMIN"], is_active: true },
    ),
  );
  mount(<Session>protected</Session>);
  expect(screen.queryByText("protected")).toBeNull();
  click("ورود سازمانی (OIDC)");
  fireEvent.change(screen.getByLabelText("کد ورود سازمانی"), {
    target: { value: "sample" },
  });
  fireEvent.change(screen.getByLabelText("تأییدکنندهٔ PKCE"), {
    target: { value: "x".repeat(43) },
  });
  click("ورود");
  await screen.findByText("protected");
  expect(mock.mock.calls.map((x) => x[0])).toEqual([
    "/api/v1/auth/login",
    "/api/v1/auth/me",
  ]);
  expect(sessionStorage.getItem(sessionKey)).toBe("sample");
});
it("posts DNS/TLS verify", async () => {
  mock.mockImplementation(async () =>
    Response.json({
      items: [
        {
          hostname: "anmd.ir",
          domain_id: "d",
          domain_role: "SHORT_LINK",
          status: "PENDING_DNS",
          tls_status: "PENDING",
        },
      ],
    }),
  );
  mount(<Domains path="/businesses/b/domains" />);
  await screen.findByText("anmd.ir");
  click("راستی‌آزمایی DNS/TLS");
  await waitFor(() =>
    expect(mock).toHaveBeenCalledWith(
      "/api/v1/businesses/b/domains/d/verify",
      expect.objectContaining({ method: "POST" }),
    ),
  );
});
it("surfaces exclusive domain conflict inside drawer", async () => {
  mock.mockImplementation(async (_, o) =>
    o.method === "POST"
      ? Response.json({ error_code: "ERR-BIZ-002" }, { status: 409 })
      : Response.json({ items: [] }),
  );
  mount(<Domains path="/businesses/b/domains" />);
  fireEvent.click(screen.getAllByText("ثبت دامنه")[0]);
  fireEvent.change(screen.getByLabelText("نام دامنه"), {
    target: { value: "Anmd.ir" },
  });
  click("ثبت");
  expect((await screen.findByRole("alert")).textContent).toContain("قبلاً");
  expect(
    mock.mock.calls.some((c) => String(c[1].body).includes("anmd.ir")),
  ).toBe(true);
});
it("replaces promotional assignments with one default and excludes OTP", async () => {
  mock.mockImplementation(async () =>
    page([
      {
        is_active: true,
        provider_code: "test",
        sender_lines: ["a", "b", "s"].map((line_id) => ({
          line_id,
          line_number: line_id,
          line_type: line_id === "s" ? "SERVICE_PATTERN" : "PROMOTIONAL",
          is_active: true,
        })),
      },
    ]),
  );
  mount(<Lines path="/businesses/brand" initial={[]} />);
  const inputs = (await screen.findAllByRole("checkbox")) as HTMLInputElement[];
  expect(inputs[4].disabled).toBe(true);
  for (const i of [0, 1, 2, 3]) fireEvent.click(inputs[i]);
  click("ذخیره خطوط");
  await waitFor(() => expect(mock.mock.calls.length).toBeGreaterThan(1));
  expect(JSON.parse(String(mock.mock.calls[1][1].body))).toEqual({
    sender_lines: [
      { sender_line_id: "a", is_default: false },
      { sender_line_id: "b", is_default: true },
    ],
  });
});
it("scopes contact query and confirmed marketing consent", async () => {
  vi.spyOn(window, "confirm").mockReturnValue(true);
  mock.mockImplementation(async () =>
    page([
      {
        contact_id: "c",
        first_name: "نمونه",
        phone_e164: "masked",
        effective_opt_out_marketing: false,
      },
    ]),
  );
  mount(<Contacts />);
  await screen.findByText("نمونه");
  click("لغو تبلیغات");
  expect(
    mock.mock.calls.find(([url]) => url.startsWith("/api/v1/contacts?"))?.[0],
  ).toContain("business_id=brand");
  await waitFor(() =>
    expect(mock).toHaveBeenCalledWith(
      "/api/v1/contacts/c/opt-out",
      expect.objectContaining({
        method: "POST",
        body: '{"business_id":"brand"}',
      }),
    ),
  );
});
it("renders four scoped preview KPIs and flags stale edits", async () => {
  mock.mockImplementation(async (path) =>
    path.endsWith("/preview")
      ? Response.json({
          matched_total: 20,
          opted_out_excluded: 0,
          known_blacklisted_count: 3,
          reachable_estimate: 17,
        })
      : page([]),
  );
  mount(<Segments />);
  await screen.findByText("پیش‌نمایش مخاطبان");
  click("پیش‌نمایش مخاطبان");
  await screen.findByText("۱۷");
  expect(screen.getByText("۰")).toBeTruthy();
  expect(
    JSON.parse(
      String(mock.mock.calls.find((c) => c[0].endsWith("/preview"))?.[1].body),
    ),
  ).toEqual({
    business_id: "brand",
    filter_ast: {
      op: "AND",
      children: [{ field: "gender", operator: "EQ", value: "MALE" }],
    },
  });
  click("شرط");
  expect(screen.getByText(/نتیجه قبلی/)).toBeTruthy();
});
it("creates a business with nullable site ID and default UTM", async () => {
  mock.mockImplementation(async () =>
    Response.json({ items: [], meta: { has_more: false, next_cursor: null } }),
  );
  mount(<Businesses />);
  fireEvent.click(screen.getAllByText("کسب‌وکار جدید")[0]);
  fireEvent.change(screen.getByLabelText("نام فارسی"), {
    target: { value: "نمونه" },
  });
  fireEvent.change(screen.getByLabelText("کد"), { target: { value: "demo" } });
  click("ذخیره");
  await waitFor(() =>
    expect(mock.mock.calls.some(([, o]) => o.method === "POST")).toBe(true),
  );
  expect(
    JSON.parse(
      String(mock.mock.calls.find(([, o]) => o.method === "POST")?.[1].body),
    ),
  ).toEqual({
    code: "demo",
    name_fa: "نمونه",
    status: "ACTIVE",
    is_default: false,
    matomo_site_id: null,
    default_utm_source: "sms",
  });
});
it("submits Gregorian contact without age and a typed numeric custom field", async () => {
  mock.mockImplementation(async () =>
    page([
      {
        attribute_key: "score",
        display_label_fa: "امتیاز",
        data_type: "NUMBER",
        is_active: true,
      },
    ]),
  );
  mount(<ContactForm row={null} close={() => {}} />);
  fireEvent.change(await screen.findByLabelText("امتیاز"), {
    target: { value: "12" },
  });
  fireEvent.change(screen.getByLabelText(/تلفن همراه/), {
    target: { value: "۰۹۰۰۰۰۰۰۰۰۰" },
  });
  fireEvent.change(screen.getByLabelText(/تولد شمسی/), {
    target: { value: "1370/05/21" },
  });
  click("ذخیره");
  await waitFor(() =>
    expect(mock).toHaveBeenCalledWith(
      "/api/v1/contacts",
      expect.objectContaining({ method: "POST" }),
    ),
  );
  const body = JSON.parse(
    String(
      mock.mock.calls.find(
        ([path, opts]) => path === "/api/v1/contacts" && opts.method === "POST",
      )?.[1].body,
    ),
  );
  expect(body).toMatchObject({
    birth_date: "1991-08-12",
    birth_year: 1991,
    custom_attributes: { score: 12 },
  });
  expect(body).not.toHaveProperty("age");
});
it("saves a reusable segment without the preview business scope", async () => {
  mock.mockImplementation(async () => page([]));
  mount(<Segments />);
  fireEvent.change(await screen.findByLabelText("نام گروه"), {
    target: { value: "آزمون" },
  });
  click("ذخیره گروه");
  await waitFor(() =>
    expect(mock).toHaveBeenCalledWith(
      "/api/v1/segments",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({
          name: "آزمون",
          filter_ast: {
            op: "AND",
            children: [{ field: "gender", operator: "EQ", value: "MALE" }],
          },
        }),
      }),
    ),
  );
});

it("uses credentials by default and hides account state on rejection", async () => {
  mock
    .mockResolvedValueOnce(
      Response.json({ error_code: "ERR-AUTH-001" }, { status: 401 }),
    )
    .mockResolvedValueOnce(Response.json({ access_token: crypto.randomUUID() }))
    .mockResolvedValueOnce(
      Response.json({ roles: ["PLATFORM_ADMIN"], is_active: true }),
    );
  mount(<Session>protected</Session>);
  const email = screen.getByLabelText("ایمیل سازمانی");
  expect(email.getAttribute("autocomplete")).toBe("username");
  click("ورود با توکن موجود");
  expect(screen.getByLabelText("توکن دسترسی سازمانی")).toBeTruthy();
  click("ورود با ایمیل و رمز عبور");
  fireEvent.change(screen.getByLabelText("ایمیل سازمانی"), {
    target: { value: "qa@example.test" },
  });
  fireEvent.change(screen.getByLabelText("رمز عبور"), {
    target: { value: crypto.randomUUID() },
  });
  click("ورود به سامانه");
  expect((await screen.findByRole("alert")).textContent).toContain(
    "ایمیل یا رمز عبور نادرست است",
  );
  click("ورود به سامانه");
  await screen.findByText("protected");
});
it("checks password confirmation before changing and signing out", async () => {
  mock.mockResolvedValueOnce(new Response(null, { status: 204 }));
  mount(<ChangePassword close={() => {}} />);
  const fill = (label: string, value: string) =>
    fireEvent.change(screen.getByLabelText(label), { target: { value } });
  const next = crypto.randomUUID();
  fill("رمز عبور فعلی", crypto.randomUUID());
  fill("رمز عبور جدید", next);
  fill("تکرار رمز عبور جدید", crypto.randomUUID());
  click("ذخیره رمز جدید");
  expect(mock).not.toHaveBeenCalled();
  fill("تکرار رمز عبور جدید", next);
  click("ذخیره رمز جدید");
  await waitFor(() => expect(mock).toHaveBeenCalledTimes(1));
  expect(mock.mock.calls[0][0]).toBe("/api/v1/auth/change-password");
});
