# Modular Specification Templates

Use these standardized templates when authoring each module of an enterprise specification. Write narrative descriptions in Technical Persian and keep all schema keys, identifiers, code snippets, HTTP constructs, and Mermaid node IDs in English.

---

## Module 00: System Overview and Glossary

````markdown
# 00 - System Overview & Ubiquitous Language

## 1. Metadata
- **Document ID:** SPEC-00
- **Version:** 1.0.0
- **Status:** Draft | Review | Approved
- **Target Scale:** [e.g., 10M contacts, peak 15,000 RPS on landing edge]

## 2. Scope & Boundaries
### In Scope
- [Bullet list of included capabilities]

### Out of Scope (Non-Goals)
- [Explicitly excluded capabilities to prevent scope creep]

## 3. Personas & Actors
| Actor ID | Role | Authentication Method | Primary Capabilities |
| :--- | :--- | :--- | :--- |
| `ACT-01` | Campaign Manager | SSO / OIDC + MFA | Create segments, launch campaigns |

## 4. Ubiquitous Language (Domain Glossary)
| Canonical Term (EN) | Persian Equivalent | Exact Definition | Forbidden Synonyms |
| :--- | :--- | :--- | :--- |
| `Contact` | مخاطب | Unique end-user identified by normalized E.164 phone number | User, Customer, Lead |
````

---

## Module 01: HLD Architecture and ADRs

Include C4 diagrams (Context, Container, Component) in Mermaid and ADRs for undecided technology choices.

````markdown
# 01 - High-Level Design (HLD) & Architecture Decisions

## 1. C4 Level 1 - System Context
```mermaid
C4Context
  title System Context Diagram
  Person(admin, "Marketing Operator", "Manages segments and SMS campaigns")
  Person(recipient, "End Recipient", "Receives SMS and opens landing link")
  System(platform, "CRM & Messaging Platform", "Segments contacts, dispatches SMS, serves landing pages")
  System_Ext(sms_gw, "SMS Aggregator Gateways", "Delivers bulk SMS and sends DLR webhooks")

  Rel(admin, platform, "Manages campaigns via Web UI", "HTTPS/REST")
  Rel(platform, sms_gw, "Submits SMS batches", "HTTPS/REST")
  Rel(sms_gw, platform, "Pushes delivery reports", "Webhook/HTTPS")
  Rel(recipient, platform, "Opens short landing URL", "HTTPS")
```

## 2. C4 Level 2 - Container Architecture
[Provide C4Container Mermaid diagram showing Web Admin App, API Gateway, Core API, OTP Gateway, Campaign Worker, Edge Link Resolver, Primary DB, Analytics Store, Cache, and Message Broker.]

## 3. Architecture Decision Records (ADRs)

### ADR-001: [Decision Title, e.g., Backend Runtime and Queue Architecture]
- **Status:** Proposed | Accepted
- **Context:** [Scale numbers, latency target, team constraints]
- **Options Evaluated:**

| Option | Strengths | Trade-offs | Fit for Scale |
| :--- | :--- | :--- | :--- |
| Option A | ... | ... | High |
| Option B | ... | ... | Medium |

- **Decision:** [Chosen option and why]
- **Consequences:** [Operational, hiring, or migration impact]
````

---

## Module 02: Data Model and Entity Lifecycles

````markdown
# 02 - Data Model, Storage Strategy & State Machines

## 1. Entity Relationship Diagram (ERD)
```mermaid
erDiagram
  CAMPAIGN ||--o{ CAMPAIGN_RECIPIENT : targets
  CONTACT ||--o{ CAMPAIGN_RECIPIENT : receives
  CAMPAIGN_RECIPIENT ||--o| SHORT_LINK : generates
```

## 2. Schema Definition: `entity_name`
- **Storage Engine:** [Finalized via ADR, e.g., PostgreSQL 16]
- **Estimated Volume (12 months):** [Exact row count and GB estimate]
- **Retention & Deletion Policy:** [Soft-delete vs. TTL archival]

| Column | Type | Nullable | Default | Constraints & Validation | Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `id` | `UUIDv7` | NO | generated | Primary Key | Time-ordered UUID |
| `phone_e164` | `VARCHAR(16)` | NO | - | Regex `^\+989[0-9]{9}$` | Unique |

### Indexes
- `idx_contacts_phone` UNIQUE (`phone_e164`)

## 3. State Machine: `CampaignStatus`
```mermaid
stateDiagram-v2
  [*] --> DRAFT
  DRAFT --> SCHEDULED : schedule()
  SCHEDULED --> PREPARING_SNAPSHOT : prepare()
  PREPARING_SNAPSHOT --> READY_FOR_APPROVAL : snapshot_ready
  READY_FOR_APPROVAL --> RUNNING : approve_and_start()
  RUNNING --> PAUSED : pause()
  PAUSED --> RUNNING : resume()
  RUNNING --> COMPLETED : all_batches_processed
  RUNNING --> FAILED : fatal_error
  SCHEDULED --> CANCELLED : cancel()
```

| From State | Event / Trigger | To State | Guard Condition | Side Effects |
| :--- | :--- | :--- | :--- | :--- |
| `DRAFT` | `schedule()` | `SCHEDULED` | `segment_count > 0` AND template valid | Lock template snapshot, emit `campaign.scheduled` |
````

---

## Module 03: API Contracts and RFC 7807 Error Catalog

````markdown
# 03 - REST API Contracts & Error Standard

## 1. Global REST Conventions
- **Base URL:** `/api/v1`
- **Auth:** `Authorization: Bearer <JWT>` (Admin) / `X-API-Key` (OTP Client Apps)
- **Idempotency:** Required header `Idempotency-Key: <UUIDv4>` on all non-idempotent `POST` mutations (24h TTL).
- **Pagination:** Cursor-based pagination (`cursor`, `limit` default 20, max 100) for large datasets.
- **Correlation:** Propagate `X-Request-Id` in all responses and logs.

## 2. Standard Error Schema (RFC 7807)
All `4xx` and `5xx` responses MUST return `Content-Type: application/problem+json`:

```json
{
  "type": "https://api.example.com/problems/validation-error",
  "title": "Validation Failed",
  "status": 422,
  "detail": "One or more request fields failed validation.",
  "instance": "/api/v1/campaigns",
  "error_code": "ERR-CMP-001",
  "trace_id": "0193a7b2-9f4c-7a10-8c3d-123456789abc",
  "errors": [
    {
      "field": "scheduled_at",
      "reason": "must be at least 5 minutes in the future in UTC ISO-8601 format"
    }
  ]
}
```

## 3. Endpoint Specification: `POST /api/v1/campaigns`
- **Linked FRs:** `FR-CMP-001`, `BR-CMP-004`
- **Authorization:** Role `CAMPAIGN_MANAGER` or `ADMIN`
- **Rate Limit:** 60 requests/min
- **Idempotency:** Mandatory `Idempotency-Key`

### Request Body (`application/json`)
```json
{
  "name": "Spring Promo",
  "segment_id": "0193a7b0-0000-7000-8000-000000000001",
  "message_template": "پیشنهاد ویژه {{first_name|دوست عزیز}}: {{short_link}}\nلغو11",
  "landing_url": "https://example.com/promo/spring",
  "scheduled_at": "2026-05-01T08:00:00Z"
}
```

### Field Constraints
| Field | Type | Required | Rules |
| :--- | :--- | :--- | :--- |
| `name` | `string` | YES | 3..120 chars, trimmed |
| `landing_url` | `string` | YES | HTTPS only, allowlisted domain |

### Responses
- `201 Created`: Returns created Campaign resource with `status: "DRAFT"`.
- `409 Conflict` (`ERR-CMP-002`): Duplicate `Idempotency-Key` with mismatched payload.
- `422 Unprocessable Entity` (`ERR-CMP-001`): Field validation error.

## 4. Centralized Error Catalog
| Error Code | HTTP Status | Problem `type` | Trigger Condition | Client Action |
| :--- | :--- | :--- | :--- | :--- |
| `ERR-CMP-001` | 422 | `.../validation-error` | Schema or business validation failure | Highlight `errors[].field` |
| `ERR-CMP-002` | 409 | `.../idempotency-conflict` | Same key reused with different body | Generate new UUID key |
| `ERR-SYS-429` | 429 | `.../rate-limit-exceeded` | Rate limit breached | Retry after `Retry-After` header |
````

---

## Module 04: Functional Module Specification

````markdown
# 04 - Module Specification: [Module Name]

## 1. Functional Requirements

### FR-MOD-001: [Action-Oriented Requirement Title]
- **Priority:** P0 (Must) | P1 (Should)
- **Actor:** `ACT-01`
- **Description:** [Precise technical description in Persian]
- **Business Rules:**
  - `BR-MOD-001`: [Exact deterministic rule]
- **Sequence Diagram:** [Mermaid `sequenceDiagram` if multi-component]

#### Acceptance Criteria (Gherkin)
```gherkin
Feature: [Feature Name]

  Scenario: AC-MOD-001 - Happy path execution
    Given [precondition with concrete data]
    When [action via API or UI]
    Then [exact status code, state transition, DB mutation, and emitted event]

  Scenario: AC-MOD-002 - Validation or permission failure
    Given [invalid state or unauthorized actor]
    When [action]
    Then the API returns HTTP 403 with RFC 7807 error_code "ERR-AUTH-003"
    And no state mutation occurs

  Scenario: AC-MOD-003 - Idempotency or concurrency edge case
    Given [duplicate request or concurrent modification]
    When [action]
    Then [deterministic conflict resolution or idempotent replay]
```
````

---

## Module 05: NFR, High-Scale Burst, Security, and Compliance

````markdown
# 05 - NFRs, Scale Capacity, Security & Compliance

## 1. Capacity & Traffic Model
| Metric | Baseline | Peak / Burst | Calculation Basis |
| :--- | :--- | :--- | :--- |
| Total Contacts | [Baseline] | [Peak] | 12-month growth projection |
| SMS Dispatch Throughput | [Baseline] | [Peak] | Multi-gateway parallel workers |
| Short-Link Burst Traffic | [Baseline] | [Peak] | Peak CTR burst after bulk SMS |

## 2. Traffic Spike & Landing Page Resilience (`NFR-SCALE-*`)
- **Edge Isolation:** Serve short-link redirects from isolated edge/redirector layer decoupled from Core CRM database.
- **Async Click Telemetry:** Return `302` immediately with `Cache-Control: no-store`; push click events asynchronously via queue/stream to analytics store (zero synchronous DB writes on hit).
- **Load Shedding & Rate Control:** Define token-bucket throttling, circuit breakers, and graceful degradation.

## 3. Opt-Out, Consent & Quiet Hours (`NFR-COMP-*`)
- **Suppression List:** Maintain fast-lookup suppression store checked immediately before promotional dispatch (never blocking OTP).
- **Opt-Out Ingestion SLA:** Process incoming opt-out keywords (e.g., `لغو11`) within defined SLA.
- **Frequency Capping & Quiet Hours:** Enforce configurable max promotional messages per contact per 24h/7d and `Asia/Tehran` send windows.
- **Audit Trail:** Store immutable consent/opt-out records.

## 4. Anti-Spam & Abuse Prevention (`NFR-SEC-*`)
- **OTP Anti-Pumping:** Enforce per-phone cooldowns, hourly/daily caps, and per-app RPS limits.
- **Bot & Scanner Filtering:** Distinguish SMS link-preview fetchers from verified human clicks.

## 5. Observability, SLA, and Disaster Recovery
- **SLOs:** Define explicit availability and latency targets per plane (OTP, Redirector, Control Plane).
- **Logging & Tracing:** Structured JSON logs with `trace_id`, strict PII masking (never log plaintext OTP codes or raw full phone numbers).
- **DR Targets:** Explicit RPO/RTO and backup verification cadence.
````
