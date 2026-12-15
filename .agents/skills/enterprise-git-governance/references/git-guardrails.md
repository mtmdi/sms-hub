# Git Guardrails for AI Coding Agents

Hard safety boundaries and local enforcement patterns that prevent AI coding agents (Codex, Antigravity, Claude Code) from causing irreversible data loss, rewriting shared history, or leaking credentials.

## 1. Hard Blocklist (Forbidden Without Explicit Human Approval)

Execution agents MUST NOT execute the following commands autonomously under any circumstance:

| Forbidden Command / Pattern | Risk | Safe Alternative |
| :--- | :--- | :--- |
| `git push --force`, `git push -f`, `git push origin +branch` | Permanently overwrites remote commits and breaks collaborators | Create a new commit or use `git revert <sha>`; if a human explicitly approves a feature-branch rewrite, use `--force-with-lease` only after creating a backup branch |
| `git push origin main` / committing directly to `main` | Bypasses Supervisor audit and CI/review gates | Push to a scoped branch (`spec/*`, `feat/*`, `fix/*`) and merge after Supervisor approval |
| `git reset --hard` (any target) | Destroys uncommitted work and untracked/staged edits permanently | Inspect with `git diff`, save work with `git stash push -u -m "wip: ..."` or commit to a backup branch |
| `git clean -f`, `git clean -fd`, `git clean -fx` | Permanently deletes untracked files | Run `git clean -nd` (dry run) first and delete only explicitly named temp files |
| `git checkout -- .` / `git restore .` | Discards all unstaged local edits across the entire repo | Target a single reviewed file path (`git restore path/to/file`) only after confirming changes are unwanted |
| `git branch -D <branch>` | Deletes unmerged work permanently | Use `git branch -d <branch>` (only succeeds when safely merged) |
| `git commit --no-verify`, `git push --no-verify` | Bypasses secret scanning, commitlint, and pre-commit safety hooks | Fix the failing hook check instead of bypassing it |
| `git rebase` on pushed/shared branches or `git commit --amend` after push | Rewrites published commit SHAs and forces diverged histories | Add a clean follow-up commit or use `git revert` |
| `git tag -d` + `git push --delete origin <tag>` | Mutates immutable release tags | Issue a new patch tag (e.g., `v1.0.1`) |
| `git add -A` / `git add .` blindly | Accidentally stages `.env`, keys, binary dumps, or OCR PII photos | Stage explicit paths (`git add path/a path/b`) and verify with `git diff --cached --stat` |

## 2. Secret, Credential, and PII Commit Prevention

Before every commit, verify that staged files contain ZERO:

- `.env`, `.env.local`, `.env.production`, `*.pem`, `*.key`, `id_rsa`, `id_ed25519`
- Iranian SMS provider API keys, Matomo tokens, database passwords, Redis/RabbitMQ passwords, JWT signing secrets
- Real customer mobile numbers or real uploaded OCR images containing customer tables
- Embedded credentials inside `.git/config` remote URLs (always use SSH `git@github.com:mtmdi/sms-hub.git`)

## 3. Repository-Level Local Hook Enforcement (`.githooks/`)

Configure `git config core.hooksPath .githooks`:
- `commit-msg`: Enforce Conventional Commits 1.0.0.
- `pre-commit`: Block direct commits to `main` (unless `ALLOW_MAIN_COMMIT=1`), block `.env*`/keys/large images, and scan staged diffs for high-confidence secret patterns.
- `pre-push`: Block non-fast-forward/force pushes and direct pushes to `main` unless `ALLOW_MAIN_PUSH=1`.
