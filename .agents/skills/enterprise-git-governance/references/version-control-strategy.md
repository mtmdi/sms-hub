# Enterprise Version Control Strategy

## 1. Branching Model
`main` is the single always-healthy trunk branch. All tasks run on short-lived scoped branches cut from `main`:
- `spec/<slug>` (specifications and ADRs)
- `feat/<slug>` (new modules, APIs, workers, UI)
- `fix/<slug>` (bug or spec defect fixes)
- `refactor/<slug>`, `test/<slug>`, `chore/<slug>`, `hotfix/<slug>`

## 2. Conventional Commits 1.0.0
`<type>(<scope>): <imperative concise summary <= 72 chars>`
Optional body + `Refs: <SPEC-XX, ADR-XXX, FR-MOD-NNN>` footer.
Allowed types: `feat`, `fix`, `docs`, `refactor`, `test`, `perf`, `build`, `ci`, `chore`, `revert`.
Project scopes: `repo`, `skills`, `spec`, `adr`, `db`, `api`, `crm`, `cmp`, `sms`, `otp`, `lnk`, `ocr`, `analytics`, `web`, `infra`, `security`.

## 3. SemVer Milestones
- `v0.1.0-spec.baseline` (Skills, `AGENTS.md`, `SPEC-00`..`SPEC-03`, `ADR-001`..`ADR-007`)
- `v0.2.0-spec.complete` (All `SPEC-04*`, `SPEC-05`, `SPEC-06`)
- `v0.3.0-mvp.core` through `v1.0.0`

## 4. Mandatory Git Telemetry Block
Every execution agent Verification Report MUST include:
- Remote URL, Active Branch, Base Branch + SHA, Created Commit SHA(s) + Subject, `git status --short`, `git diff --stat`, and Guardrails Check confirmation.
