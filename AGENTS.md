# Project Agent Constitution (`AGENTS.md`)

## 1. Project Identity
Internal single-tenant **Iranian SMS Marketing Platform, Organizational OTP Gateway, Unique Short-Link Click Attribution Engine, and Image-to-Contact OCR Ingestion Pipeline**.

## 2. Multi-Agent Governance Protocol
- **Architect & Supervisor (Gemini):** Defines architecture, reviews outputs, approves ADRs, and issues scoped English task prompts.
- **Execution Agents (Codex / Antigravity Hydrogen):** Authorized scoped-branch execution agents that implement specifications, code, migrations, and tests strictly within the scope of the active prompt under Gemini Supervisor and `enterprise-git-governance`.
- **Source of Truth Hierarchy:**
  1. Approved Architecture Decision Records (`docs/adrs/`)
  2. Approved Modular Specifications (`docs/specs/`)
  3. Project Domain & Engineering Skills (`.agents/skills/`)

## 2.1. Execution Environment & Infrastructure Topology
1. **Documentation & Repository Control Workspace (macOS):** `/Users/ahmad/Desktop/work/sms-hub` (retires `/Users/ahmad/Desktop/work/crm`). Remains the authoritative workspace for maintaining all documentation, specs (`docs/specs/*`), ADRs (`docs/adrs/*`), `AGENTS.md`, `docs/PROGRESS-LOG.md`, `.agents/skills/*`, and Git/PR operations over SSH (`git@github.com:mtmdi/sms-hub.git`).
2. **Application Runtime Host (SSH alias: `SMS-hub`, `192.168.1.28`):** Used **strictly for executing/running the `sms-hub` application stack** and its non-DB containerized services (`api`, `redirector`, `worker-otp`, `worker-bulk`, `worker-analytics`, isolated Python `ocr-worker` in `ocr_isolated` with `egress=DENY ALL`, React `web` build/serve, RabbitMQ, `redis-otp`, `redis-edge`, private MinIO, and Self-Hosted Matomo). NOT used as the documentation authoring host, and MUST NOT host a local PostgreSQL container.
3. **Shared Single-Instance Database Host (SSH alias: `postgress`, `192.168.1.27`):** Existing shared single-instance PostgreSQL 16 host already serving other organizational applications. Hosts BOTH `smshub_dev` and `smshub_prod` as separate logical databases inside the **same existing PostgreSQL instance** (ZERO hard cluster/instance separation, ZERO secondary port `5433`, and ZERO changes to shared host/cluster-wide configs).

### Shared Database Safety Guardrails (Hard Rules for Codex & Antigravity Hydrogen)
- **Dev-Only Agent Access:** Execution agents MUST ONLY connect to `smshub_dev` using dedicated `smshub_dev_*` credentials (`smshub_dev_app`, `smshub_dev_migrator`, `smshub_dev_edge_ro`).
- **Strict Production & Co-Hosted DB Isolation:** Execution agents MUST NEVER connect to, query, migrate, seed, or run tests against `smshub_prod` or ANY other organizational application's database on `postgress`.
- **Zero Shared-Instance Reconfiguration:** Execution agents MUST NEVER alter shared instance or server configuration files (`postgresql.conf`, `pg_hba.conf`, host firewall rules, or global cluster parameters) or restart the PostgreSQL service on `postgress`. Isolation is strictly logical at the database and `sms-hub` role level (`CONNECTION LIMIT`, `statement_timeout`, `REVOKE CONNECT ... FROM PUBLIC`, and client-side TLS compatible with existing server settings).
- **Zero Prod-to-Dev PII Copy:** Execution agents MUST NEVER copy unmasked production PII from `smshub_prod` into `smshub_dev`.

## 3. Mandatory Project Skills (`.agents/skills/`)
Before designing, writing specs, reviewing architecture, or writing code, load the relevant skill(s) and ONLY the reference files required for the current task:

1. **`.agents/skills/iran-sms-platform-architect/SKILL.md`** (Always active for domain logic)
   - `references/iran-telecom-and-otp.md` — Iranian sender lines (service vs. promotional), phone normalization (`+989XXXXXXXXX`), GSM-7/UCS-2 part calculation, multi-provider failover, OTP gateway API, DLR, cost ledger.
   - `references/audience-crm-and-campaigns.md` — Extensible contact profiles (core + custom attributes), Filter AST segmentation, audience snapshot freeze, campaign state machine, pre-send cost guardrails.
   - `references/shortlink-click-attribution.md` — Per-recipient non-sequential short links, `302` redirector, SMS preview-bot filtering, profile attribution, Matomo/GA4 integration with strict PII hygiene.
   - `references/image-contact-ingestion.md` — 6-stage OCR/Vision extraction pipeline, Persian normalization, deduplication, staging-first human review.
2. **`.agents/skills/enterprise-spec-architect/SKILL.md`** (Active for all SRS/HLD/LLD/API/ADR authoring)
   - `references/modular-spec-templates.md`
   - `references/quality-checklist.md`
3. **`.agents/skills/dashboard-design/SKILL.md`** (Active for analytics UI, campaign metrics, and click attribution screens)
4. **`.agents/skills/enterprise-git-governance/SKILL.md`** (Always Active Across Every Phase)
   - `references/git-guardrails.md`
   - `references/version-control-strategy.md`

## 4. Non-Negotiable Engineering Rules for Execution Agents (Codex & Antigravity Hydrogen)
- **Strict Scope Adherence:** Never expand scope beyond the active task prompt. If you detect a missing requirement or conflicting spec, stop and flag it under `Open Questions` instead of guessing silently.
- **No Premature Tech-Stack Lock-In:** Do not hardcode frameworks, databases, or brokers in requirements/specs until locked by an accepted ADR in `docs/adrs/`.
- **Six Domain Invariants:** Never violate OTP-vs-Bulk queue/line isolation, canonical `+989XXXXXXXXX` phone normalization, rendered-message UCS-2 part calculation, `302` bot-filtered non-PII short links, staging-first OCR ingestion, or immutable cost ledgers.
- **Verification Report (Required on Every Task):** End every completed task with a concise structured report for Gemini containing:
  1. `Files Created / Modified`
  2. `Checks & Tests Run` (exact commands and pass/fail status)
  3. `Spec / Invariant Compliance`
  4. `Assumptions or Blockers for Supervisor Review`
  5. `Git Governance Telemetry` (remote, active branch, base branch and SHA, commit SHAs and subjects, `git status --short`, `git diff --stat`, exact validation commands, and Guardrails Check)

## 5. Repository & Version Control

- **Official remote** uses the SSH URL `git@github.com:mtmdi/sms-hub.git`.
- **Protected trunk** is `main`. After the initial bootstrap, use a dedicated `spec/*`, `feat/*`, `fix/*`, or `chore/*` branch from up-to-date `main` and submit it for Supervisor review before merging.
- **Local hooks** live in `.githooks/`. Activate them in each checkout with `git config core.hooksPath .githooks`.
- **Forbidden Git operations** include force-pushing, `git reset --hard`, `git clean -f/-fd`, bypassing hooks with `--no-verify`, and direct commits or pushes to `main` after the authorized bootstrap. The bootstrap flags `ALLOW_MAIN_COMMIT=1` and `ALLOW_MAIN_PUSH=1` apply only to that initial operation.
- **Staging and history** require explicit project paths, inspection of the staged diff, and atomic Conventional Commits with traceability references. Exclude secrets, real PII, database dumps, and raw OCR images.

### GitHub CLI (`gh`) SSH Pull Request Workflow

- Confirm the active GitHub account and SSH Git protocol with `gh auth status`. Push the scoped branch with `git push -u origin <branch>` and submit it with `gh pr create --base main --head <branch>`.
- Execution agents must leave each PR open for Gemini Supervisor review until Gemini explicitly grants `APPROVED FOR MERGE`. Never pass `--admin` or `--force`.
- After approval, merge with `gh pr merge <PR_NUMBER> --merge --delete-branch`. Verify the PR state is `MERGED` and sync local `main` only with `git checkout main && git pull --ff-only origin main && git fetch --prune origin`.
- If the merged local branch remains, verify its tip is an ancestor of `main` and remove it with `git branch -d <branch>`.

### Documentation Protocol — Append-Only Progress Log

- Read [docs/PROGRESS-LOG.md](docs/PROGRESS-LOG.md) first in every new session to recover the project state, then follow its references.
- At the end of every work cycle, before opening or finalizing a PR, append one factual, English-only entry at the bottom. Cite exact commit SHAs, repository-relative file paths, verified PR numbers where available, and command outputs or exit results relevant to the handoff.
- Preserve earlier entries. Correct factual errors only, with `[CORRECTION <YYYY-MM-DD>]`, the corrected evidence, and the historical context.
- On a scoped branch, record the implementation commit SHAs already available. If the PR exists, include its number and mark it `PR: pending merge`. If it has yet to be created, record the branch and mark PR creation pending. Append the verified merge SHA in the next cycle after Supervisor-approved merge.

## Mandatory Playwright gate for UI and full-stack changes

Every UI or full-stack PR must pass `make test-e2e-web` locally and the **Playwright E2E & RTL QA** job before merge. Install locked dependencies with `npm ci` in `web/` and install Chromium with `npx playwright install --with-deps chromium`. Keep Vitest and the existing verification gates. Extend `web/e2e/` with deterministic synthetic fixtures and browser coverage for each changed workflow.

Test the production preview without external requests. Check Persian RTL, LTR phone and host fields, persisted light and dark themes, and document overflow at 1440x900, 1024x768 and 390x844. Fail on uncaught exceptions, application console errors, unexpected network failures, or PII, JWT or API key output. Never commit reports, traces, screenshots or real user data. Only failed offline CI runs may upload the report.

For authorized Phase 8 full-stack smoke only, provide an approved `PLAYWRIGHT_BASE_URL` and run `make test-e2e-live`. This selects read-only `@live-smoke` cases without mocks, preview server or diagnostic captures. Record offline and live results separately in the verification report.
