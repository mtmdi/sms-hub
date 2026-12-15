---
name: enterprise-git-governance
description: Enterprise Git version control strategy, destructive-command guardrails, branching model, Conventional Commits, SemVer tagging, secret hygiene, and multi-agent repository supervision. Use in every phase of software engineering (specifications, ADRs, architecture, backend/frontend/worker coding, migrations, refactoring, testing, releases) whenever designing agent prompts, committing changes, managing branches or pull requests, auditing Git history, or enforcing safe Git operations for AI coding agents like Codex or Antigravity.
---

# Enterprise Git Governance

Continuous, phase-spanning version control governance combining strict AI-agent destructive-command guardrails with enterprise branching, Conventional Commits, Semantic Versioning, and supervisor-audited release hygiene.

## When to Use

- Bootstrapping a repository, `.gitignore`, branch rules, or Git hooks for a new project
- Issuing prompts to execution agents (such as Codex or Antigravity) that create or modify specifications, ADRs, schemas, or source code
- Reviewing an agent's Verification Report before approving commits, merges, tags, or releases
- Resolving merge conflicts, recovering from bad commits, or planning hotfixes and rollbacks
- Auditing Git history, commit hygiene, secret/PII leakage, or release versioning

## Reference Library

Load only the reference file relevant to the current task:

- `references/git-guardrails.md` - Hard blocklist of destructive Git commands for AI agents, safe non-destructive alternatives, secret/PII commit prevention, and local hook/wrapper enforcement.
- `references/version-control-strategy.md` - Branching model (short-lived feature/spec/fix branches off `main`), Conventional Commits grammar, SemVer tagging, atomic commit sizing, PR/merge gates, and rollback procedures.

## Core Governance Invariants

Enforce these seven invariants across every phase (Specs, ADRs, Implementation, QA, Release):

1. **Zero Destructive Commands by Agents:** Execution agents must never run `git push --force` (`-f`), `git reset --hard`, `git clean -f/-fd`, `git checkout -- .`, `git restore --worktree .` without targeted paths, `git branch -D`, `git rebase` on pushed branches, or `--no-verify` to bypass hooks. Any history rewrite requires explicit human approval and a backup branch/tag first.
2. **Protected `main` Branch Discipline:** Never commit unreviewed feature or spec work directly to `main` after initial bootstrap. Every task runs on a dedicated scoped branch (`spec/*`, `feat/*`, `fix/*`, `chore/*`, `docs/*`, `hotfix/*`) and merges into `main` only after Supervisor audit and passing checks.
3. **One Task, One Scoped Branch, Atomic Commits:** Each prompt corresponds to one branch and one or more cohesive, reviewable commits following Conventional Commits (`type(scope): subject`). Never bundle unrelated refactors, formatting sweeps, and feature changes in one commit.
4. **Mandatory Git Telemetry in Every Verification Report:** Every execution agent task must report: active branch name, base branch, `git status --short`, `git diff --stat`, created commit SHA(s) with commit messages, and exact test/lint/validation commands run.
5. **Zero Secrets, Credentials, or Real PII in Git:** Never commit `.env` files, SMS provider API keys, SSH private keys, database dumps, or real user phone numbers/OCR contact photos. Enforce `.gitignore` plus pre-commit scanning before every commit.
6. **Spec-to-Code Traceability in Commits:** Reference requirement, spec, or ADR IDs in commit footers or bodies (e.g., `Refs: SPEC-04A, FR-CRM-001, ADR-002`) so every code change traces back to an approved specification.
7. **Reversible Rollbacks Over History Rewrites:** Once a commit is pushed to a shared remote (`origin`), fix mistakes forward with `git revert <sha>` rather than rewriting shared history.

## Multi-Agent Workflow (Supervisor + Execution Agent)

### Phase 1: Task Assignment (Supervisor)

1. Specify the exact branch name to create from an up-to-date `main` (e.g., `spec/spec-04a-crm-segmentation` or `feat/phase-2-otp-gateway`).
2. Specify the exact allowed file scope and expected Conventional Commit type and scope (e.g., `docs(spec-crm): ...` or `feat(otp): ...`).
3. Include the mandatory Git safety constraints and required Git telemetry block in the task prompt.

### Phase 2: Execution (Codex / Antigravity)

1. Verify clean working tree (`git status`) and sync `main` with `git fetch origin` before branching.
2. Create or switch to the assigned branch; never work directly on `main`.
3. Implement only within allowed paths, run all required tests and validators, and inspect `git diff --staged` before committing.
4. Commit using Conventional Commits (never use `--no-verify` or `git add -A` blindly; stage explicit paths).
5. Push ONLY the assigned feature branch (`git push -u origin <branch>`) when instructed, and return the Verification Report.

### Phase 3: Supervisor Audit and Merge

1. Inspect the Verification Report: branch name, file scope, diff summary, commit messages, and test results.
2. Reject or request amendments if out-of-scope files were touched, secrets/PII appear, checks failed, or commit conventions were broken.
3. Approve merge into `main` and tag milestones using SemVer (`v0.x.y-spec.N`, `v1.0.0`).

## Verification Checklist

Before approving any commit, branch push, or merge to `main`, verify:

- [ ] Working branch is NOT `main` (except initial repository bootstrap) and follows naming taxonomy
- [ ] `git status --short` shows zero untracked junk files, build artifacts, or unintended edits
- [ ] Zero forbidden destructive Git flags (`--force`, `--hard`, `--no-verify`, `-fd`) were used
- [ ] Zero secrets, API keys, `.env` files, or real PII/OCR images are staged or committed
- [ ] Commit message(s) strictly follow Conventional Commits with traceability refs (`SPEC-*`, `ADR-*`, `FR-*`)
- [ ] All phase-appropriate checks (Mermaid/JSON/schema validation, unit/integration tests, lint, build) passed before commit
- [ ] Remote `origin` sync status is verified without force-pushing
