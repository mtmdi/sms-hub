# Iranian Telecom Rules, SMS Providers, and OTP Gateway

Domain rules and architectural patterns for sending marketing SMS and organizational OTPs through Iranian SMS web service providers.

## 1. Iranian Sender Lines and Telecom Compliance

Iranian mobile operators (MCI/Hamrah-e-Aval, Irancell, Rightel, Shatel Mobile) enforce strict separation between promotional and transactional SMS:

- **Promotional Lines (`خط تبلیغاتی`):** Standard shared or dedicated lines (e.g., 1000, 2000, 3000, 5000, 9000 prefixes). Messages are blocked for recipients on the telecom promotional blacklist (`لیست سیاه مخابرات`), which can be 30% to 50%+ of Iranian mobile numbers. Must respect quiet hours (typically 22:00 to 08:00 Asia/Tehran) and include an opt-out instruction (such as `لغو11`).
- **Service Lines (`خط خدماتی`) and Pattern/Lookup APIs (`ارسال سریع / پترن`):** Pre-registered transactional lines or provider-hosted verified templates (e.g., Kavenegar `VerifyLookup`, MeliPayamak shared pattern, FarazSMS/IPPanel pattern, SMS.ir verify). These bypass the telecom blacklist and are mandatory for reliable OTP delivery.
- **Rule:** Never route OTP traffic through a promotional line, and never send promotional marketing text through a service/pattern line (violating operator rules leads to permanent line revocation).

## 2. Canonical Phone Normalization

Normalize every phone number at system ingress before validation, deduplication, lookup, or storage:

1. Convert Persian digits (`۰۱۲۳۴۵۶۷۸۹`) and Arabic-Indic digits (`٠١٢٣٤٥٦٧٨٩`) to ASCII (`0-9`).
2. Strip spaces, hyphens, parentheses, dots, and invisible Unicode marks (`\u200c`, `\u200e`, `\u200f`, `\ufeff`).
3. Normalize prefixes:
   - `00989XXXXXXXXX` -> `+989XXXXXXXXX`
   - `989XXXXXXXXX` -> `+989XXXXXXXXX`
   - `09XXXXXXXXX` -> `+989XXXXXXXXX`
   - `9XXXXXXXXX` (10 digits starting with 9) -> `+989XXXXXXXXX`
4. Validate against canonical regex `^\+989[0-9]{9}$`. Reject landlines (`021...`) or malformed numbers with explicit validation errors.
5. Keep `+989XXXXXXXXX` as the single internal representation. Convert to provider-expected format (`09...` or `989...`) strictly inside each provider adapter.

## 3. SMS Encoding and Part Count Calculation

SMS billing in Iran is strictly per part (page/segment), and Persian SMS uses UCS-2 (UTF-16) encoding:

| Encoding | Trigger Condition | Single-Part Max | Multi-Part Max (per part) |
| :--- | :--- | :--- | :--- |
| **GSM-7** | Every character is in standard GSM 03.38 7-bit alphabet | 160 chars | 153 chars |
| **UCS-2** | Contains ANY Persian/Arabic char, emoji, ZWNJ (`\u200c`), or non-GSM char | 70 chars | 67 chars |

Key implementation rules:

- In GSM-7, extended characters (`^`, `{`, `}`, `\`, `[`, `~`, `]`, `|`, `€`) consume 2 septets instead of 1.
- A single Persian character or hidden ZWNJ anywhere in the text switches the entire message to UCS-2.
- Always calculate parts on the **final rendered message** (including substituted profile variables, unique short URL, and opt-out suffix like `\nلغو11`).
- Expose a live encoding and part-count preview in the campaign editor so operators immediately see when adding 2 characters pushes a campaign from 1 part to 2 parts (doubling total campaign cost).

## 4. Multi-Provider Adapter and Failover

Design a clean hexagonal port (`SmsProviderPort`) so the platform supports multiple Iranian providers (such as Kavenegar, MeliPayamak, FarazSMS/IPPanel, SMS.ir, Ghasedak) without coupling core logic to vendor SDKs:

- **Adapter Capabilities:** `sendBulk()`, `sendPatternOtp()`, `fetchDeliveryStatus()`, `getAccountBalance()`, `normalizeError()`.
- **Unified Error Taxonomy:** Map vendor-specific numeric error codes into standard internal errors: `AUTH_ERROR`, `INSUFFICIENT_CREDIT`, `INVALID_RECIPIENT`, `TELECOM_BLACKLISTED`, `RATE_LIMITED`, `TEMPLATE_NOT_APPROVED`, `PROVIDER_UNAVAILABLE`, `TIMEOUT`.
- **OTP Failover Policy:** Configure ordered provider routes (Primary -> Secondary) per traffic type. Trigger automatic failover for OTP on connect/read timeout (e.g., >3 seconds), HTTP 5xx, circuit breaker open, or `INSUFFICIENT_CREDIT`. Do NOT failover on `INVALID_RECIPIENT`.
- **Bulk Routing Policy:** Allow per-campaign or default provider selection based on tariff, line availability, and remaining balance.

## 5. Organizational OTP Gateway API

The platform serves as the central SMS gateway for internal organizational applications:

- **Authentication and Tenant/App Attribution:** Issue distinct API keys or service tokens per internal application (`client_app_id`, e.g., `ecommerce-web`, `mobile-app`, `hr-portal`) with scoped permissions (OTP only vs. transactional alerts) and independent rate quotas.
- **Idempotency:** Require an `Idempotency-Key` header on `POST /v1/otp/send`. Retrying the same key within the TTL window returns the original dispatch record without sending a second SMS.
- **Anti-Abuse and Anti-Pumping Rate Limits:** Enforce layered limits:
  - Per recipient phone cooldown (e.g., max 1 OTP per 60-120 seconds per `client_app_id` + `purpose`).
  - Per recipient phone hourly and daily cap.
  - Per `client_app_id` requests-per-second (RPS) ceiling.
- **Bulkhead Isolation:** OTP requests execute on a dedicated high-priority path (synchronous dispatch or dedicated ultra-fast worker queue) completely isolated from bulk campaign queues and workers.
- **Security Hygiene:** Never store or log plaintext OTP codes in database columns, audit trails, or observability logs. Store only template ID, masked payload metadata, dispatch status, provider reference ID, and latency metrics.

## 6. Delivery Reports (DLR) and Cost Ledger

### Delivery State Machine

Normalize all provider delivery statuses into a canonical lifecycle:

`QUEUED -> DISPATCHING -> ACCEPTED_BY_PROVIDER -> DELIVERED | FAILED_BLACKLIST | FAILED_INVALID_NUMBER | FAILED_OPERATOR | FAILED_PROVIDER | EXPIRED`

### Dual DLR Collection

Many Iranian gateways have delayed webhooks, IP restrictions, or polling-only status endpoints:

- Implement webhook receivers (with signature/IP allowlist validation and idempotent upsert) for providers that support push DLR.
- Always pair with a scheduled **DLR Reconciliation Poller** that batch-queries providers for messages still in `ACCEPTED_BY_PROVIDER` after progressive intervals (e.g., 2m, 15m, 1h, 6h, 24h) until a terminal state or 48-hour expiry is reached.
- When DLR confirms `FAILED_BLACKLIST`, update the contact's `telecom_blacklisted_at` signal so future promotional campaigns can optionally warn or skip known blacklisted numbers.

### SMS Volume and Cost Accounting Ledger

Maintain an append-only ledger for accurate financial reporting across campaigns and internal OTP apps:

- Record per message (or reconciled batch): `ledger_entry_id`, `traffic_type` (`CAMPAIGN` | `OTP`), `campaign_id` or `client_app_id`, `provider_id`, `line_number`, `encoding` (`GSM7` | `UCS2`), `part_count`, `unit_tariff_irr`, `estimated_cost_irr`, `final_billed_cost_irr`, `delivery_status`, `refunded_flag`, and `created_at`.
- Support provider tariff tables with effective dates (`effective_from`, `effective_to`) because Iranian SMS operator tariffs change periodically; historical campaign costs must remain immutable when tariffs change.
- Track provider wallet balance snapshots and alert operators before balance drops below threshold (critical to prevent OTP outages).
