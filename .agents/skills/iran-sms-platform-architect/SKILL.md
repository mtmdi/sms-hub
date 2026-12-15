---
name: iran-sms-platform-architect
description: Domain architecture, engineering guardrails, and implementation rules for an internal Iranian SMS marketing platform and organizational OTP gateway. Use whenever designing, writing technical specs (SRS, HLD, LLD, API contracts), reviewing architecture, or writing code for Iranian SMS campaigns, OTP gateway APIs, Iranian SMS providers (Kavenegar, MeliPayamak, FarazSMS, SMS.ir, Ghasedak), extensible contact profiles and segmentation, SMS part and cost tracking, unique per-recipient short links, click-to-profile attribution with Matomo or GA4, or OCR/Vision contact extraction from images.
---

# Iran SMS Platform Architect

Domain-specific architecture and engineering skill for an internal single-tenant Iranian SMS marketing platform, organizational OTP gateway, unique short-link click attribution engine, and image-to-contact ingestion pipeline.

## When to Use

- Defining requirements, SRS, HLD, LLD, data models, or API contracts for this SMS and OTP platform (pair with `enterprise-spec-architect`)
- Designing analytics screens, campaign funnels, or click attribution dashboards (pair with `dashboard-design`)
- Reviewing architecture, making technology or scale trade-offs via ADRs, or auditing specs before implementation
- Writing backend, worker, redirector, gateway adapter, or OCR ingestion code for any module of this system

## Reference Library

Load only the reference file(s) relevant to the current module or question before designing, specifying, or coding:

- `references/iran-telecom-and-otp.md` - Iranian SMS telecom rules (service vs. promotional lines, telecom blacklist, Pattern/Lookup APIs), GSM-7 vs. UCS-2 Persian part math, phone normalization, OTP gateway API, provider failover, DLR, and cost ledger.
- `references/audience-crm-and-campaigns.md` - Extensible contact profile modeling (core fields plus dynamic custom attributes), audience segmentation, audience snapshots, campaign lifecycle state machine, templating, and pre-send cost guardrails.
- `references/shortlink-click-attribution.md` - Per-recipient unique short-link generation, low-latency redirector, SMS preview-bot filtering, click-to-profile attribution joins, and Matomo/GA4 integration with strict PII hygiene.
- `references/image-contact-ingestion.md` - End-to-end OCR and Vision-LLM pipeline for extracting contacts from images, Persian normalization, confidence scoring, deduplication, and human-in-the-loop staging review.

## Architectural Invariants

Enforce these six invariants across all specs, architecture reviews, and code implementations. Violating any of them causes severe operational, financial, or data-integrity failures in production:

1. **Strict OTP vs. Bulk Isolation (Bulkhead):** Never share queues, worker pools, rate limiters, or Iranian sender lines between organizational OTP traffic and bulk marketing campaigns. OTP requires dedicated low-latency queues, service/pattern lines (`خط خدماتی / پترن`), and sub-second-to-few-second dispatch guarantees even during a massive marketing blast.
2. **Canonical Phone Identity (`+989XXXXXXXXX`):** Normalize every phone number at system ingress (UI, CSV, Image OCR, OTP API) by converting Persian/Arabic digits, stripping invisible Unicode characters, and converting to canonical `+989XXXXXXXXX`. Translate to provider-specific formats (`09...` or `989...`) only inside the provider adapter boundary.
3. **Rendered-Message Part and Cost Accounting:** Always compute SMS part counts on the final rendered text (after substituting profile variables, exact unique short URL, and mandatory opt-out text) using exact GSM-7 vs. UCS-2 boundaries. Never estimate campaign cost from raw template length alone, and always reconcile estimated cost against provider Delivery Reports (DLR).
4. **Per-Recipient Unique Short Links with Bot Filtering and PII Hygiene:** Issue one unique, non-sequential short code per `(campaign_id, campaign_recipient_id)`. Filter automated SMS preview fetchers before counting human clicks, keep first-party click logs as the source of truth for profile attribution, and never pass raw PII (phone numbers or names) in GA4 URLs or events.
5. **Staging-First Image OCR Ingestion:** Never write OCR/Vision-extracted contacts directly into the master contact table. Route all image extractions through a staging batch with per-field confidence scores, deterministic phone/city validation, duplicate classification, and explicit human approval.
6. **Tech-Stack Agnostic Until Design ADRs:** Keep requirements and domain contracts independent of specific languages, frameworks, databases, or brokers until the design phase. When stack or scaling choices arise, document options, trade-offs, and measurable decision criteria in formal Architecture Decision Records (ADRs).

## Workflow by Project Phase

### 1. Requirements and Specification Authoring

1. Identify which modules are in scope for the current document and load the corresponding `references/*.md` files.
2. Map all domain terms consistently in English identifiers (with Persian business labels where helpful for Iranian telecom concepts).
3. Pair with `enterprise-spec-architect` to generate modular SRS, ERD/lifecycles, API contracts, and Gherkin acceptance scenarios that explicitly test Iranian edge cases (UCS-2 part jumps, telecom blacklist DLR, OTP failover, preview-bot clicks, OCR partial failures).

### 2. Architecture Review and ADR Decisions

1. Verify physical or logical isolation between the four runtime planes: Control Plane (Admin/CRM/Campaigns), OTP Gateway Plane (low-latency synchronous API + fast workers), Bulk Campaign Plane (throttled async workers + DLR pollers), and Redirector/Analytics Plane (high-throughput `GET /{code}` edge service).
2. Defer concrete tech stack and scale sizing to explicit ADRs (e.g., ADR-01 Primary DB and Custom Attributes Storage, ADR-02 Queue/Broker for OTP vs. Bulk Isolation, ADR-03 Analytics Stack Matomo vs. GA4 vs. First-Party, ADR-04 OCR/VLM Engine Selection).
3. Challenge every external integration (Iranian SMS providers, Matomo/GA4, OCR engine) for timeout behavior, retry idempotency, Iran network/sanction reliability, and cost predictability.

### 3. Implementation and Code Review

1. Enforce adapter boundaries (`SmsProviderPort`, `AnalyticsTrackerPort`, `OcrExtractorPort`) so swapping an Iranian SMS provider or OCR backend requires zero changes to core domain logic.
2. Enforce idempotency keys on OTP API requests, campaign recipient dispatches, DLR updates, and OCR batch commits.
3. Verify secret and PII hygiene: never log plaintext OTP codes, provider API keys, or unmasked phone numbers in debug logs or external analytics payloads.

## Verification Checklist

Before signing off on any spec section, architecture diagram, or code module, verify:

- [ ] OTP and marketing traffic use separate queues, rate limiters, and sender-line configurations
- [ ] Phone normalization handles Persian/Arabic numerals, whitespace, ZWNJ/RTL marks, and `09` / `989` / `00989` / `+989` prefixes
- [ ] SMS part calculator accounts for UCS-2 (70/67 chars) whenever any Persian character, emoji, or ZWNJ is present
- [ ] Short-link redirector returns `302` with `Cache-Control: no-store`, uses non-sequential codes, and separates raw clicks from bot-filtered human clicks
- [ ] No phone number, full name, or raw PII is forwarded in GA4 query parameters or events
- [ ] Image OCR pipeline lands records in a reviewable staging table with duplicate detection before touching master contacts
- [ ] Every cost-bearing action (OTP send, campaign send) writes an immutable cost/volume ledger entry reconcilable with provider DLR

## Gotchas

- **Silent UCS-2 Cost Doubling:** Copy-pasting Persian punctuation, emojis, or hidden Zero-Width Non-Joiner (`\u200c`) characters into an otherwise Latin SMS flips encoding from GSM-7 (160 chars) to UCS-2 (70 chars) and multiplies SMS cost by 2x to 3x.
- **301 Redirect Cache Poisoning:** Using HTTP `301 Moved Permanently` on short links causes mobile browsers to cache the redirect and bypass the server on repeat clicks, permanently losing repeat-click analytics. Always use `302`.
- **SMS Link-Preview Click Inflation:** iOS Messages and Android Messages automatically fetch URLs inside SMS messages to show link previews. Without `HEAD`/User-Agent/timing filtering, CTR reports look artificially high and corrupt demographic attribution.
- **Iranian GA4 Access Constraints:** Client-side Google Analytics scripts can be blocked or degraded for Iranian users due to sanctions or network filtering. Always maintain a first-party click ledger and prefer self-hosted Matomo (or server-side event forwarding) for reliable click analytics.
- **Storing Static Age:** Storing an integer `age` column goes stale every year and breaks segmentation. Store `birth_date` or `birth_year` (with `age_recorded_at` when inferred from an image or form).
