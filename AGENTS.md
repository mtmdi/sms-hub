# Project Agent Constitution (`AGENTS.md`)

## 1. Project Identity
Internal single-tenant **Iranian SMS Marketing Platform, Organizational OTP Gateway, Unique Short-Link Click Attribution Engine, and Image-to-Contact OCR Ingestion Pipeline**.

## 2. Multi-Agent Governance Protocol
- **Architect & Supervisor (Gemini):** Defines architecture, reviews outputs, approves ADRs, and issues scoped English task prompts.
- **Execution Agent (Codex):** Implements specifications, code, migrations, and tests strictly within the scope of the active prompt.
- **Source of Truth Hierarchy:**
  1. Approved Architecture Decision Records (`docs/adrs/`)
  2. Approved Modular Specifications (`docs/specs/`)
  3. Project Domain & Engineering Skills (`.agents/skills/`)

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

## 4. Non-Negotiable Engineering Rules for Codex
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
