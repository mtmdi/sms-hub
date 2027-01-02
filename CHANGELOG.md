# Changelog

## v1.0.0 — Release candidate

This release candidate consolidates the single-organization SMS platform and its multi-business domain model. The release tag is pending supervisor approval.

### Milestones and architecture

- `v0.1.0-spec.baseline` established the overview, architecture, data model, API contracts and initial decisions.
- `v0.2.0-spec.complete` froze the modular specifications, traceability and test plan.
- `ADR-001` through `ADR-008` record the technology stack, PostgreSQL data model, messaging isolation, SMS providers, click analytics, on-premises OCR, deployment topology and multi-business domain design.

### Phases 1–8

- Phase 1 delivered isolated infrastructure, schema migrations, contracts and scaffolding. The database has 36 tables and two PII-free edge views. OpenAPI specifies 71 operations and 60 problem-detail error codes.
- Phase 2 delivered phone normalization, segmentation, dates, national-code validation and SMS part calculation. Phase 3 added the organizational OTP gateway and provider adapter.
- Phase 4 added contact profiles, custom attributes, tags, consent and dynamic segmentation. Phase 5 added campaign dispatch, cost accounting, short links and click analytics.
- Phase 6 added isolated, human-reviewed OCR ingestion and a local vision model option. Phase 7 delivered the Persian RTL administration interface, including multi-business workflows. Phase 8 added the web container, API parity, persistent refresh sessions, Playwright E2E and RTL QA.

### Architectural invariants

- `INV-001` isolates OTP from promotional dispatch. `INV-002` normalizes Iranian mobile identity across ingress boundaries.
- `INV-003` calculates message parts from rendered content and preserves an append-only cost ledger. `INV-004` protects link attribution and filters preview bots while limiting PII exposure.
- `INV-005` requires OCR staging and human review before contact updates. `INV-006` requires implementation and deployment alignment with accepted architecture decisions.

### Acceptance

- The supervisor reports live checkpoints `CP-01` through `CP-04`, including `CP-03B`, as passed.
- The supervisor reports Phase 8 Proofs A–E as passed, including loopback web binding, refresh persistence after restart, OCR cancellation and object purge, live Playwright, redirector measurement and a seven-container PII audit. Redirector p95 was reported as 0.63 ms over 100 requests.
- The supervisor reports **GO FOR v1.0.0** readiness. Final release approval, merge and tagging remain pending.
