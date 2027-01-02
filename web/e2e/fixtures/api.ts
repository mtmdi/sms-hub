export const loginProbe = crypto.randomUUID();
import type { Route } from "@playwright/test";
export const phone = "+98912" + "0000000",
  jwt = "eyJ0ZXN0IjoxfQ.eyJ0ZXN0IjoxfQ.synthetic",
  secret = "qa-only-ephemeral-value";
export const uid = (n: number) =>
  "01950000-0000-7000-8000-" + String(n).padStart(12, "0");
const at = "2026-12-01T08:00:00Z";
const meta = { has_more: false, next_cursor: null };
export const pixel = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
  "base64",
);
const biz = {
  business_id: uid(1),
  name_fa: "نمونه",
  code: "demo",
  status: "ACTIVE",
  matomo_site_id: null,
  is_default: true,
  default_utm_source: "sms",
};
const domain = {
  domain_id: uid(2),
  hostname: "go.example.test",
  domain_role: "SHORT_LINK",
  status: "ACTIVE",
  tls_status: "ACTIVE",
  is_primary: true,
};
const providers = ["PROMOTIONAL", "SERVICE_PATTERN"].map((kind, i) => ({
  provider_id: uid(10 + i),
  provider_code: "KAVENEGAR",
  account_key: i ? "service" : "bulk",
  account_line_type: kind,
  is_active: true,
  low_balance_threshold_irr: 1000,
  wallet_balance_irr: i ? 4000 : 500,
  wallet_observed_at: at,
  sender_lines: [
    {
      line_id: uid(20 + i),
      line_type: kind,
      is_active: true,
      line_number: i ? "30002" : "30001",
    },
  ],
}));
const attr = {
  attribute_key: "score",
  data_type: "NUMBER",
  display_label_fa: "امتیاز",
  is_active: true,
  is_filterable: true,
  updated_at: at,
};
const person = {
  contact_id: uid(5),
  phone_e164: phone,
  first_name: "آزمایشی",
  last_name: "نمونه",
  gender: "UNKNOWN",
  city_id: null,
  province_id: null,
  opt_out_marketing: false,
  custom_attributes: {},
  row_version: 1,
  updated_at: at,
};
const client = {
  client_app_id: uid(6),
  app_key: "portal",
  rps_limit: 5,
  phone_cooldown_seconds: 60,
  phone_hourly_cap: 5,
  phone_daily_cap: 10,
  is_active: true,
  scopes: ["otp:send"],
  ambiguous_timeout_policy: "FAILOVER_ON_AMBIGUOUS_TIMEOUT",
  updated_at: at,
};
const segment = {
  segment_id: uid(7),
  name: "مشتریان",
  segment_version: 1,
  filter_ast: {
    op: "AND",
    children: [{ field: "gender", operator: "EQ", value: "MALE" }],
  },
  updated_at: at,
};
const campaign = {
  campaign_id: uid(8),
  business_id: uid(1),
  status: "DRAFT",
  name: "بهار",
  segment_id: uid(7),
  message_template: "سلام",
  snapshot_revision: 0,
  created_at: at,
  updated_at: at,
};
const counts = {
  raw_clicks: 250,
  verified_human_clicks: 200,
  unique_human_clickers: 125,
};
const summary = {
  ...counts,
  as_of: at,
  campaign_id: uid(8),
  delivered_count: 250000,
  human_ctr_pct: 0.05,
  cost_per_human_click_irr: null,
  click_capture_partial: true,
  dlr_reconciliation_pending_count: 8,
};
const batch = {
  batch_id: uid(9),
  source_image_count: 1,
  staged_row_count: 1,
  status: "READY_FOR_REVIEW",
  review_revision: 1,
  duplicate_image_warnings: [],
};
const row = {
  staged_contact_id: uid(31),
  source_image_id: uid(32),
  batch_id: batch.batch_id,
  source_row_index: 0,
  field_confidence: { phone_e164: 0.84 },
  raw_extracted_payload: { raw_phone: "123" },
  normalized: { phone_e164: null, custom_attributes: {} },
  row_classification: "INVALID",
  approval_decision: "PENDING",
  validation_errors: [
    { code: "INVALID_PHONE", field: "phone_e164", severity: "ERROR" },
  ],
  conflict_diff: [],
};
export function fixtures() {
  const state = {
    role: "PLATFORM_ADMIN",
    conflict: true,
    revision: 1,
    commits: 0,
    unexpected: 0,
  };
  const contacts = [{ ...person }],
    domains = [
      { ...domain },
      {
        ...domain,
        domain_id: uid(3),
        hostname: "shop.example.test",
        domain_role: "FIRST_PARTY_DESTINATION",
      },
    ];
  const brands = [{ ...biz }],
    attrs = [attr],
    staged = structuredClone(row),
    current = { ...batch };
  let lines = [{ sender_line_id: uid(20), is_default: true }];
  let labels = [{ tag_id: uid(70), slug: "vip", label_fa: "وفادار" }];
  async function serve(route: Route) {
    const req = route.request(),
      url = new URL(req.url()),
      path = url.pathname.slice("/api/v1".length),
      method = req.method();
    const body = req.headers()["content-type"]?.includes("application/json")
      ? req.postDataJSON()
      : {};
    const send = (json: unknown, status = 200, tag?: number) =>
      route.fulfill({
        status,
        json,
        headers: tag ? { ETag: '"v' + tag + '"' } : {},
      });
    const problem = (status: number, error_code: string) =>
      route.fulfill({
        status,
        contentType: "application/problem+json",
        json: {
          type: "about:blank",
          title: "Fixture error",
          detail: "Fixture error",
          instance: path,
          trace_id: uid(40),
          status,
          error_code,
        },
      });
    const list = (data: unknown[]) => send({ data, meta });
    const items = (items: unknown[]) => send({ items, meta });
    const bizPath = "/businesses/" + uid(1),
      ocr = "/ocr/batches/" + uid(9);
    if (
      path === "/auth/change-password" &&
      method === "POST" &&
      body.current_password &&
      body.new_password &&
      body.current_password !== body.new_password
    )
      return route.fulfill({ status: 204 });
    if (
      path === "/auth/login" &&
      body.email &&
      (!body.password || body.email !== "qa@example.test")
    )
      return problem(401, "ERR-AUTH-001");
    if (path === "/auth/logout" && method === "POST")
      return route.fulfill({ status: 204 });
    if (path === "/auth/login" && body.code === "expired")
      return problem(401, "ERR-AUTH-003");
    if (path === "/auth/login" && method === "POST")
      return send({ access_token: jwt });
    if (
      path.startsWith("/otp/dispatches/") &&
      method === "GET" &&
      req.headers()["x-api-key"] === secret
    )
      return send({
        dispatch_id: uid(48),
        status: "ACCEPTED_BY_PROVIDER",
        masked_phone: "+989******00",
        provider_used: "KAVENEGAR",
        failover_triggered: true,
      });
    if (req.headers().authorization !== "Bearer " + jwt) {
      state.unexpected++;
      return problem(401, "ERR-AUTH-001");
    }
    if (method === "GET") {
      switch (path) {
        case "/auth/me":
          return send({
            admin_user_id: uid(4),
            display_name: "کاربر نمونه",
            roles: [state.role],
            is_active: true,
          });
        case "/geo/provinces":
          return send({ data: [{ province_id: 28, name_fa: "تهران" }] });
        case "/geo/cities":
          return send({
            data: [{ province_id: 28, city_id: 2801, name_fa: "تهران" }],
          });
        case "/businesses":
          return items(brands);
        case "/businesses/" + uid(50):
          return send({ business: brands[1], domains: [], sender_lines: [] });
        case bizPath:
          return send({ business: brands[0], domains, sender_lines: lines });
        case bizPath + "/domains":
          return items(domains);
        case "/providers":
          return list(providers);
        case "/tags":
          return list(labels);
        case "/ocr/batches":
          return list([current]);
        case "/otp/dispatches":
          return list([
            {
              created_at: at,
              dispatch_id: uid(48),
              masked_phone: "+989***0000",
              status: "FAILED",
              provider_id: uid(77),
              part_count: 2,
              estimated_cost_irr: 1400,
              actual_cost_irr: 1300,
              failover_triggered: true,
            },
          ]);
        case "/contacts": {
          const text = url.searchParams.get("q") ?? "",
            tag = url.searchParams.get("tag_id");
          return list(
            contacts.filter(
              (c) =>
                (!tag ||
                  ((c as { tag_ids?: string[] }).tag_ids ?? []).includes(
                    tag,
                  )) &&
                JSON.stringify(c).includes(text),
            ),
          );
        }
        case "/custom-attributes":
          return list(attrs);
        case "/segments":
          return list([segment]);
        case "/campaigns":
          return list([campaign]);
        case "/campaigns/" + uid(8) + "/analytics/summary":
          return send(summary);
        case "/campaigns/" + uid(8) + "/analytics/breakdown":
          return send({
            campaign_id: uid(8),
            as_of: at,
            group_by: url.searchParams.get("group_by"),
            data: [{ group_key: "1", group_label: "تهران", ...counts }],
            meta,
            time_to_first_click_histogram: [
              { from_sec: 0, to_sec: 60, count: 100 },
              { from_sec: 60, to_sec: 300, count: 25 },
            ],
            histogram_missing_count: 0,
          });
        case "/reports/costs": {
          const factor = url.searchParams.has("traffic_type") ? 1 : 2;
          return send({
            from: url.searchParams.get("from"),
            to: url.searchParams.get("to"),
            traffic_type: url.searchParams.get("traffic_type"),
            gsm7_parts: 1,
            ucs2_parts: 2,
            gsm7_cost_irr: 100,
            ucs2_cost_irr: 200,
            daily: [{ day: "2026-12-01", parts: 10, cost_irr: 320 }],
            ledger_entry_count: factor * 2,
            total_parts: factor * 100,
            estimated_cost_irr: factor * 10000,
            reconciled_billed_cost_irr: factor * 9000,
            refunded_cost_irr: 0,
            net_billed_cost_irr: factor * 9000,
          });
        }
        case "/otp/client-apps":
          return items([client]);
        case "/otp/client-apps/" + uid(6):
          return send(
            { ...client, rps_limit: state.revision === 1 ? 5 : 8 },
            200,
            state.revision,
          );
        case "/otp/templates":
          return items([
            {
              template_id: uid(45),
              template_key: "login",
              template_version: 1,
              line_type: "SERVICE_PATTERN",
              provider_pattern_id: "demo",
            },
          ]);
        case "/ocr/templates":
          return list([
            {
              template_id: uid(30),
              name_fa: "جدول",
              template_key: "DBEAVER_GRID_12COL",
              template_version: 1,
            },
          ]);
        case ocr:
          return send(current, 200, current.review_revision);
        case ocr + "/staged-contacts":
          return list([staged]);
        case ocr + "/images/" + uid(32):
          return route.fulfill({ contentType: "image/png", body: pixel });
      }
    }
    switch (method + " " + path) {
      case "POST /businesses":
        brands.push({ ...body, business_id: uid(50) });
        return send(brands[1], 201);
      case "PATCH " + bizPath:
        Object.assign(brands[0], body);
        return send(brands[0]);
      case "POST " + bizPath + "/domains":
        if (domains.some((d) => d.hostname === body.hostname))
          return problem(409, "ERR-BIZ-002");
        domains.push({
          ...domain,
          ...body,
          domain_id: uid(51),
          is_primary: false,
          status: "PENDING_DNS",
        });
        return send(domains[2], 201);
      case "POST " + bizPath + "/domains/" + uid(51) + "/verify":
        domains[2].status = "DNS_VERIFIED";
        return send(domains[2]);
      case "PATCH " + bizPath + "/domains/" + uid(51):
        Object.assign(domains[2], body);
        return send(domains[2]);
      case "DELETE " + bizPath + "/domains/" + uid(51):
        domains.pop();
        return route.fulfill({ status: 204 });
      case "PUT " + bizPath + "/sender-lines":
        lines = body.sender_lines;
        return send({ sender_lines: lines });
      case "POST /tags": {
        const t = { tag_id: uid(71), ...body };
        labels = labels.filter((x) => x.slug !== body.slug).concat(t);
        return send(t, 201);
      }
      case "DELETE /tags/" + uid(71):
        labels = labels.filter((x) => x.tag_id !== uid(71));
        return send({ tag_id: uid(71) });
      case "PUT /contacts/" + uid(5) + "/tags":
        Object.assign(contacts[0], body);
        return send(contacts[0]);
      case "POST " + ocr + "/cancel":
        Object.assign(current, { status: "CANCELLED", purged_at: at });
        return send(current, 202, 4);
      case "POST /contacts":
        contacts.push({ ...person, ...body, contact_id: uid(52) });
        return send(contacts[1], 201);
      case "PATCH /contacts/" + uid(5):
        Object.assign(contacts[0], body);
        return send(contacts[0]);
      case "POST /contacts/" + uid(5) + "/opt-out":
        return send({ ...contacts[0], effective_opt_out_marketing: true });
      case "POST /custom-attributes":
        attrs.push({ ...attr, ...body });
        return send(attrs[1], 201);
      case "POST /segments/preview":
        return send({
          matched_total: 420,
          opted_out_excluded: 20,
          known_blacklisted_count: 50,
          reachable_estimate: 350,
        });
      case "POST /campaigns":
        return send({ ...campaign, ...body, campaign_id: uid(59) }, 201);
      case "POST /ocr/batches":
        return send({ ...current, status: "UPLOADED" }, 202);
      case "PATCH " + ocr + "/staged-contacts/" + uid(31):
        if (body.reviewer_edits?.phone_e164)
          Object.assign(staged, {
            normalized: {
              phone_e164: body.reviewer_edits.phone_e164,
              custom_attributes: {},
            },
            row_classification: "NEW",
            validation_errors: [],
          });
        staged.approval_decision = body.approval_decision;
        current.review_revision++;
        return send(
          { review_revision: current.review_revision, staged_contact: staged },
          200,
          current.review_revision,
        );
      case "POST " + ocr + "/commit":
        state.commits++;
        current.status = "COMPLETED";
        return send(
          { ...current, status: "COMMITTING" },
          202,
          current.review_revision,
        );
      case "POST /otp/client-apps":
        return send({ ...client, ...body, api_key: secret }, 201);
      case "PATCH /otp/client-apps/" + uid(6):
        if (state.conflict) {
          state.conflict = false;
          state.revision++;
          return problem(412, "ERR-SYS-004");
        }
        return send({ ...client, ...body }, 200, ++state.revision);
      case "POST /otp/templates":
        return problem(422, "ERR-OTP-003");
    }
    state.unexpected++;
    return problem(404, "ERR-SYS-001");
  }
  return { state, serve };
}
