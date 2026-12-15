# Specification Quality & AI-Agent Readiness Checklist

Run this audit before marking any specification module complete. Fix every failed check before presenting the final document.

## 1. Anti-Ambiguity & Measurability

- [ ] Zero qualitative buzzwords ("fast", "scalable", "secure", "high performance", "easy") remain without numeric thresholds.
- [ ] Every requirement, business rule, error code, and ADR carries a unique ID (`FR-*`, `BR-*`, `NFR-*`, `ERR-*`, `ADR-*`, `AC-*`).
- [ ] Every external assumption is stated explicitly rather than implied.
- [ ] Canonical glossary terms are used consistently with zero unapproved synonyms.

## 2. Language & Formatting Compliance

- [ ] Narrative prose and rationale are in clear Technical Persian (unless English-only was requested).
- [ ] All schema keys, endpoint paths, HTTP methods, enum values, DB column names, error codes, and Mermaid node IDs are in English.
- [ ] Every Mermaid diagram uses valid syntax (no bare special characters or unquoted non-ASCII text in node IDs).

## 3. Contract & AI Coding Agent Readiness

- [ ] Every REST endpoint specifies method, path, auth/RBAC scope, rate limit, idempotency rule, full JSON request/response payloads, and field validation constraints.
- [ ] All `4xx` and `5xx` error responses conform to RFC 7807 (`application/problem+json`) and appear in the centralized Error Catalog.
- [ ] Every persistent entity includes data types, nullability, constraints, primary/foreign keys, indexes, and retention policy.
- [ ] Every stateful entity includes a complete State Machine with guards and forbidden transitions.
- [ ] Every Functional Requirement has Gherkin Acceptance Criteria covering Happy Path, Auth/Validation Failure, and Concurrency/Idempotency Edge Cases.

## 4. High-Scale & Domain Resilience (When Applicable)

- [ ] Undecided backend/database/broker stack items are addressed via formal ADRs with options, trade-offs, and a clear recommendation.
- [ ] Burst traffic scenarios (such as SMS-driven landing page spikes) isolate public read/redirect paths from transactional core databases.
- [ ] Asynchronous pipelines define retry policies (exponential backoff + jitter), idempotency keys, and Dead-Letter Queue (DLQ) handling.
- [ ] Opt-out/suppression enforcement, frequency capping, quiet hours, and anti-spam/abuse controls are explicitly specified with measurable SLAs.
- [ ] PII fields (e.g., phone numbers, personal metadata) have explicit encryption-at-rest, TLS-in-transit, and log-masking rules.

## 5. End-to-End Traceability

- [ ] Every `FR-*` maps to at least one API endpoint or async worker flow and at least one `AC-*` Gherkin scenario.
- [ ] Every `NFR-*` maps to an architectural mechanism in HLD (`01`) and a verification method (load test, chaos test, security scan).
