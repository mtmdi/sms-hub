# Extensible Contact CRM, Segmentation, and Campaign Management

Domain rules for storing rich, extensible contact profiles, building dynamic target audiences, and executing reliable marketing campaigns.

## 1. Extensible Contact Profile Data Model

The audience database must support fast filtering on standard demographic attributes while allowing business operators to add arbitrary custom fields in the future without schema migrations or code deployments.

### Hybrid Profile Architecture

1. **Core Indexed Fields (`contacts` table):**
   - `contact_id` (UUID/ULID primary key)
   - `phone_e164` (`+989XXXXXXXXX`, unique index)
   - `first_name`, `last_name`
   - `gender` (`MALE`, `FEMALE`, `OTHER`, `UNKNOWN`)
   - `birth_date` (nullable date) and `birth_year` (nullable integer) - never store static `age` as the primary field because age decays every year. If an import only provides an age, compute `birth_year` and record `age_recorded_at`.
   - `province`, `city` (normalized against canonical Iranian province/city reference table)
   - `opt_out_marketing` (boolean, default `false`) and `opt_out_at`
   - `telecom_blacklisted` (boolean, default `false`) and `telecom_blacklisted_at` (signal from provider DLR)
   - `source_type` (`MANUAL`, `CSV_IMPORT`, `IMAGE_OCR`, `API`) and `source_batch_id`
   - `custom_attributes` (structured flexible storage, e.g., JSONB or indexed typed EAV, finalized in design ADR)
   - `created_at`, `updated_at`

2. **Custom Attribute Registry (`custom_attribute_definitions` table):**
   - Controls schema governance for future fields added by admins.
   - Fields: `attribute_key` (immutable slug, e.g., `loyalty_tier`, `favorite_category`), `display_label_fa`, `data_type` (`STRING`, `NUMBER`, `BOOLEAN`, `DATE`, `ENUM`, `STRING_ARRAY`), `enum_options`, `is_filterable`, `is_active`.
   - Validate incoming custom field values against this registry on UI entry, CSV/OCR import, and API updates so segmentation queries remain reliable.

3. **Tags and Behavioral Signals:**
   - Support lightweight many-to-many `contact_tags` for ad-hoc grouping (e.g., `vip-1405`, `exhibition-lead`).
   - Keep marketing consent (`opt_out_marketing`) strictly separate from OTP eligibility: opting out of marketing campaigns must NEVER block a user from receiving login/security OTPs.

## 2. Audience Segmentation Engine

Design segmentation around a composable, serializable Filter AST (Abstract Syntax Tree) rather than hardcoded form columns:

- **Logical Combinators:** Nested `AND` / `OR` groups with `NOT` support.
- **Supported Predicates:**
  - Core demographic fields (`city IN ['تهران', 'کرج']`, `gender = 'FEMALE'`, `computed_age BETWEEN 25 AND 40`).
  - Dynamic custom attributes (`custom.loyalty_tier = 'GOLD'`, `custom.last_purchase_date >= '2026-01-01'`).
  - Tags (`has_tag('summer-event')`).
  - Campaign and click behavior (`clicked_campaign(campaign_id)` or `not_sent_sms_in_last_days(7)`).
- **Live Audience Preview:** Provide an estimate endpoint (`POST /v1/segments/preview`) returning total matched contacts, opted-out exclusions, known blacklisted count, and final reachable count before creating or launching a campaign.
- **Audience Snapshot Freeze:** When a campaign transitions to execution, freeze the matched recipients and their relevant profile attributes (city, gender, age bucket, key custom attributes) into `campaign_recipients`. This guarantees historical CTR and demographic click analysis stay accurate even if a contact later edits their profile or leaves a dynamic segment.

## 3. Campaign Lifecycle and Execution

### Campaign State Machine

`DRAFT -> SCHEDULED -> PREPARING_SNAPSHOT -> READY_FOR_APPROVAL -> RUNNING -> PAUSED -> COMPLETED | CANCELLED | FAILED`

### Message Templating and Personalization

- Support variable placeholders referencing core and custom attributes (e.g., `{{first_name|دوست عزیز}}`) with mandatory fallback values so empty profile fields never produce broken sentences.
- Support a dedicated short-link placeholder (e.g., `{{short_link}}`) that is replaced at dispatch time with each recipient's unique short URL.
- Compute part count and cost estimation using the **actual rendered message per recipient** during `PREPARING_SNAPSHOT` (since varying names change character length and can push individual recipients across the 70-char UCS-2 boundary).

### Pre-Send Cost Guardrails and Frequency Capping

- **Frequency Capping:** Configurable global rule (e.g., max 2 promotional SMS per contact per 7 days) to avoid audience fatigue and opt-outs; allow explicit admin override for critical announcements.
- **Budget Guardrail:** Calculate `total_recipients`, `total_parts`, and `estimated_cost_irr` during snapshot preparation. Require explicit confirmation (or reject launch) if estimated cost exceeds the campaign budget cap or current provider wallet balance.
- **Quiet Hours Scheduler:** All scheduled times operate in `Asia/Tehran` timezone. If a running campaign enters quiet hours (default 22:00 to 08:00 Tehran time), automatically pause dispatch and resume at the next allowed window without duplicating already-sent recipients.

### Reliable, Idempotent Dispatch

- Enforce a unique constraint on `(campaign_id, contact_id)` in `campaign_recipients`.
- Dispatch in bounded batches respecting provider rate limits (TPS throttling) and backpressure.
- Track per-recipient status independently so pausing, resuming, or retrying transient provider failures only processes `PENDING` or retryable rows and never double-sends an already-accepted SMS.
