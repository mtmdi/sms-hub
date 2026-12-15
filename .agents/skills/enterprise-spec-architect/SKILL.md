---
name: enterprise-spec-architect
description: Architect and author modular, enterprise-grade technical specifications (SRS, HLD, LLD, API contracts, data models, and NFRs) usable by both human engineering teams and AI coding agents. Use whenever the user asks to write a technical spec, system specification, software architecture document, PRD-to-spec translation, module specification, API contract spec, or enterprise blueprint for a web application or scalable distributed system.
---

# Enterprise Spec Architect

Design and produce rigorous, modular, implementation-ready technical specifications for enterprise web applications and high-scale distributed systems. Every specification produced under this skill serves two audiences simultaneously: human engineering teams (architects, backend, frontend, security, QA) and AI coding agents that generate code and automated tests directly from the spec.

## When to Use

Trigger this skill when the user asks to:

- Write a technical specification, SRS, HLD, LLD, or system blueprint for a web application or platform.
- Break down a product concept or PRD into modular engineering specs (architecture, data model, REST/event APIs, module requirements, NFRs).
- Define machine-actionable API contracts, data schemas, state machines, and Gherkin acceptance criteria.
- Establish Architecture Decision Records (ADRs) when backend, database, or infrastructure choices are not yet finalized.
- Specify high-scale, burst-traffic, compliance, or anti-abuse requirements (such as bulk messaging, campaign landing spikes, opt-out handling, and anti-spam controls).

## Core Output Standards

### 1. Language Policy

Write explanatory prose, business rules, and architectural rationale in clear **Technical Persian (فارسی فنی)** unless the user explicitly requests English-only output. Keep all technical identifiers, field names, JSON keys, HTTP methods, endpoint paths, status codes, enum values, database columns, requirement IDs, Mermaid node IDs, and code/OpenAPI blocks in **English**. This prevents translation drift between documentation and source code.

### 2. Dual-Audience Precision (Human + AI Coding Agents)

Write every section so a human engineer can review intent quickly while an AI coding agent can implement without guessing:

- Define explicit JSON schemas, OpenAPI 3.1 snippets, TypeScript/SQL-like types, and exact validation rules (min/max length, regex, nullable, default values).
- Specify explicit State Machines for every entity with a lifecycle (e.g., Campaign, Message, Order, User) listing valid transitions, triggers, guards, and forbidden transitions.
- Ban vague adjectives such as "fast", "scalable", "secure", "reliable", or "user-friendly". Replace every qualitative claim with a measurable target (e.g., `p95 latency <= 200ms at 5,000 RPS`, `RPO <= 5 minutes`, `RTO <= 15 minutes`).

### 3. Modular Document Architecture

Never dump an entire enterprise system into a single monolithic wall of text. Structure specifications as numbered, loosely coupled modules so teams and agents can load only the relevant slice:

1. `00-system-overview-and-glossary.md` - Scope, personas, Ubiquitous Language glossary, constraints, and external dependencies.
2. `01-hld-architecture-and-adrs.md` - C4 Context/Container/Component diagrams, service boundaries, data flows, and ADRs for undecided stack decisions.
3. `02-data-model-and-lifecycles.md` - ERD, table/collection schemas, partitioning/indexing strategy, retention/archiving, audit trail, and entity State Machines.
4. `03-api-contracts-and-errors.md` - REST API conventions, versioning, pagination, idempotency, rate limits, OpenAPI/JSON request-response contracts, and RFC 7807 error catalog.
5. `04-module-<name>-spec.md` - Functional requirements per domain module with Business Rules, Edge Cases, Sequence Diagrams, and Gherkin Acceptance Criteria.
6. `05-nfr-scale-security-compliance.md` - Capacity model, burst/traffic-spike resilience, IAM/RBAC, OWASP controls, observability, disaster recovery, and domain compliance (opt-out, anti-spam, privacy).
7. `06-traceability-and-test-plan.md` - Traceability matrix mapping Business Goals -> FRs -> APIs -> Gherkin Scenarios -> NFRs.

When working interactively across turns, produce the master index first, then generate one module at a time in full depth rather than summarizing all modules superficially.

### 4. Requirement ID Taxonomy

Assign a unique, immutable ID to every requirement and rule so downstream tickets, code comments, and tests can reference it directly:

- `FR-<MOD>-NNN` : Functional Requirement (e.g., `FR-CMP-001`)
- `BR-<MOD>-NNN` : Business Rule (e.g., `BR-CMP-012`)
- `NFR-<CAT>-NNN` : Non-Functional Requirement (`PERF`, `SCALE`, `SEC`, `REL`, `OBS`, `COMP`)
- `ADR-NNN` : Architecture Decision Record
- `ERR-<MOD>-NNN` : Application Error Code mapped to RFC 7807 `type`
- `AC-<MOD>-NNN` : Gherkin Acceptance Criterion linked to an `FR`

## Mandatory Engineering Conventions

Read `references/modular-spec-templates.md` before drafting any specification module so every section matches the exact contract layout.

### 1. Mermaid Diagrams with C4 Model

Include valid Mermaid diagrams to eliminate spatial and behavioral ambiguity:

- Use **C4 Model** (`C4Context`, `C4Container`, `C4Component` or clean Mermaid `flowchart` structured strictly by C4 boundaries) in HLD documents.
- Use `sequenceDiagram` for every multi-service, asynchronous, or failure-sensitive flow (including retries, webhooks, and callbacks).
- Use `erDiagram` for persistent data relationships and `stateDiagram-v2` for entity lifecycles.

### 2. Gherkin Acceptance Criteria

Express all testable behavior for every Functional Requirement in strict Gherkin (`Feature`, `Scenario`, `Given`, `When`, `Then`, `And`). Every FR must include at least:

- One Happy Path scenario.
- One Validation or Authorization Failure scenario.
- One Concurrency, Idempotency, or Edge-Case scenario (e.g., duplicate request, timeout, partial failure).

### 3. RFC 7807 API Error Standard

Standardize all REST API error responses using **RFC 7807 (Problem Details for HTTP APIs)** with `Content-Type: application/problem+json`. Every error contract must define `type`, `title`, `status`, `detail`, `instance`, `error_code`, `trace_id`, and (for validation failures) an `errors` array with `field` and `reason`. Maintain a centralized error catalog mapping every `ERR-<MOD>-NNN` to its HTTP status and client recovery behavior.

### 4. Handling Undecided Stack Choices via ADRs

When the backend stack, database engine, queue/broker, or hosting topology is not locked in advance, do not guess silently. Create an explicit **ADR-NNN** table comparing 2 to 3 realistic options against the project's scale, latency, team constraints, and operational cost, state a recommended default, and list the exact decision criteria and consequences.

### 5. High-Scale Burst, Opt-Out, and Anti-Abuse Coverage

For any system involving high-volume customer outreach, public landing links, bulk messaging (SMS/Email/Push), or multi-million user scale, explicitly specify these mandatory resilience and compliance blocks:

- **Traffic Spike / Burst Protection:** Model the thundering-herd burst (e.g., millions of SMS deliveries driving simultaneous clicks to a landing URL within 30 to 120 seconds). Specify edge caching/CDN strategy, short-link resolver isolation, async write-behind click tracking, queue buffering, backpressure, circuit breakers, and graceful degradation.
- **Consent and Opt-Out Enforcement:** Define single-source-of-truth suppression lists, instant opt-out ingestion (e.g., reply keywords like `لغو11` or `STOP`, web unsubscribe links), pre-dispatch suppression checks, quiet hours / frequency capping, and immutable consent audit logs.
- **Anti-Spam and Abuse Prevention:** Specify per-tenant and per-recipient rate limits, content/template approval workflows, suspicious-link/phishing protection, sender reputation/throttling controls, and bot/crawler filtering on landing page click analytics.

## Workflow Steps

1. **Lock Scope and Assumptions:** Confirm target scale (total records, peak RPS, burst factor), known tech stack vs. undecided stack items (to be handled via ADRs), and regulatory or domain constraints. State explicit assumptions for any omitted detail instead of stalling.
2. **Propose the Modular Blueprint:** Output the modular document map (`00` through `06`) tailored to the user's domain and agree on generation order (default: start with `00` and `01`, then `02` and `03`, then `04` per module, then `05` and `06`).
3. **Load Reference Templates:** Read `references/modular-spec-templates.md` to structure each module consistently.
4. **Author Deep, Actionable Modules:** Write one complete module at a time without truncating schemas, state transitions, error codes, or Gherkin scenarios. Use exact requirement IDs throughout.
5. **Run the Quality Audit:** Before finalizing any spec document, verify it against `references/quality-checklist.md` to catch vague NFRs, missing edge cases, broken traceability, or ambiguous contracts for AI coding agents.

## Gotchas

- **Do not compress schemas into prose:** Writing "the endpoint accepts campaign details and returns an ID" fails AI coding agents and causes backend/frontend drift. Always provide full JSON payloads, field types, constraints, and status codes.
- **Do not mix domain specifics into reusable rules:** Keep architectural standards separate from business glossary terms so requirements remain traceable.
- **Do not skip failure paths in asynchronous flows:** At multi-million scale, partial batch failures, provider timeouts, duplicate delivery webhooks, and dead-letter queues (DLQs) are normal operating states, not rare exceptions. Specify idempotency keys and retry/backoff rules explicitly.
- **Keep Mermaid syntax clean:** Avoid unescaped special characters or Persian punctuation inside Mermaid node IDs; keep node IDs in ASCII English and put Persian labels inside quoted strings.
