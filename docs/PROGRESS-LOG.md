# Progress Log (Append-Only Session Handoff Ledger)

Read this file first to recover the current `sms-hub` project state in a new session. Start with the latest cycle, then read the linked specifications, decisions, and pull requests.

## Mandatory Rules

1. **Append-only.** Append one chronological entry at the bottom at the end of every work cycle.
2. **Immutability and corrections.** Preserve past entries. Correct factual errors only. Mark each correction with `[CORRECTION <YYYY-MM-DD>]`, cite the evidence, and preserve the original historical context.
3. **Strict traceability.** Trace every fact to a verified Git commit SHA, Git tag, GitHub PR number, repository file path, or recorded command output. Record observed states and distinguish proposed or pending work from completed work.
4. **English only.** Write every section and future entry in English.

## Entry Template

```markdown
## Cycle <NNN> — <YYYY-MM-DD> | <Task ID> (<Short Title>)

- **Branch / PR / Merge SHA / Tag** <branch, PR number or pending state, verified commit SHAs, tag if present>
- **Artifacts Created or Modified** <exact repo-relative paths>
- **Verified Checks & Command Outputs** <commands, exit status, and relevant counts or results>
- **Key Decisions & Locked State** <specification or ADR section references and verified state>
- **Next Active Step & Open Blockers** <pending action, approval, or unresolved dependency>
```

## Cycle 001 — 2026-12-15 | INIT (Initial remote commit)

- **Branch / PR / Merge SHA / Tag** `main` root commit `d3ca9f3da793ea3bc272d088c9d2cf1c03aac94270c18738c1e918c6335a9431`.
- **Artifacts Created or Modified** [README.md](../README.md).
- **Verified Checks & Command Outputs** `git ls-tree -r --name-only d3ca9f3` exited 0 and listed one file, `README.md`. The commit is the oldest entry in the first-parent history of `origin/main`.
- **Key Decisions & Locked State** The remote repository history starts with the README.
- **Next Active Step & Open Blockers** The bootstrap appears in cycle 002.

## Cycle 002 — 2026-12-15 | CHORE-GIT-01 (Repository and specification baseline)

- **Branch / PR / Merge SHA / Tag** `main` commits `424e23f9aae2da32e5a85df4bd6aac1027ee1006e7c7c583868a52d3615d509b`, `f4ef3032c17d66a38cb95cbd60b3f6cfb587e24abebccb8775a775693818a018`, and `af2fd6b1941ece79c2b7c0cee891d500d7cc91bb860ed8f8ece033dc2c44181a`. Annotated tag `v0.1.0-spec.baseline` points to the third commit.
- **Artifacts Created or Modified** [AGENTS.md](../AGENTS.md), [Git hooks](../.githooks/), [project skills](../.agents/skills/), [.gitignore](../.gitignore), [.gitattributes](../.gitattributes), [SPEC-00](specs/00-system-overview-and-glossary.md), [SPEC-01](specs/01-hld-architecture-and-adrs.md), [SPEC-02](specs/02-data-model-and-lifecycles.md), [SPEC-03](specs/03-api-contracts-and-errors.md), and [ADR-001 through ADR-007](adrs/).
- **Verified Checks & Command Outputs** `git tag -n1` listed one baseline tag. `git rev-parse --verify v0.1.0-spec.baseline^{commit}` returned the third commit. `git merge-base --is-ancestor v0.1.0-spec.baseline origin/main` exited 0. `git ls-remote --tags origin` showed the same tag and peeled commit.
- **Key Decisions & Locked State** The tag records the Git governance bootstrap, the overview, architecture, data model, API contracts, and the seven ADRs. The ADR index is in SPEC-01.
- **Next Active Step & Open Blockers** The first module specification appears in cycle 003.

## Cycle 003 — 2026-12-15 | SPEC-04A (CRM and segmentation)

- **Branch / PR / Merge SHA / Tag** `spec/spec-04a-crm-segmentation` merged into `main` at `1627e225f7c2b57d6e9ef1a3e379658149b1f0434d3a73e94d89b2238de2dc73`. The Git merge subject records the branch merge.
- **Artifacts Created or Modified** [SPEC-04A](specs/04-module-crm-segmentation-spec.md).
- **Verified Checks & Command Outputs** `git log --merges --oneline origin/main` includes the merge. `git show --first-parent --name-only 1627e22` listed the CRM specification.
- **Key Decisions & Locked State** SPEC-04A defines contact normalization, Filter AST validation, and the audience snapshot handoff.
- **Next Active Step & Open Blockers** Campaign and cost rules appear in cycle 004.

## Cycle 004 — 2026-12-15 | SPEC-04B (Campaigns and SMS costs)

- **Branch / PR / Merge SHA / Tag** `spec/spec-04b-campaigns-cost` merged into `main` at `2c00f58a2626c7335269c0ea4d97eb88f6551139388748c6041aaeee0e38bb6c`. The Git merge subject records the branch merge.
- **Artifacts Created or Modified** [SPEC-04B](specs/04-module-campaigns-cost-spec.md).
- **Verified Checks & Command Outputs** `git log --merges --oneline origin/main` includes the merge. `git show --first-parent --name-only 2c00f58` listed the campaign specification.
- **Key Decisions & Locked State** SPEC-04B defines audience freeze, rendered-message part counting, delivery reconciliation, and the append-only cost ledger.
- **Next Active Step & Open Blockers** The OTP gateway specification appears in cycle 005.

## Cycle 005 — 2026-12-16 | SPEC-04C (Organizational OTP gateway)

- **Branch / PR / Merge SHA / Tag** `spec/spec-04c-otp-gateway`, [PR #1](https://github.com/mtmdi/sms-hub/pull/1), `MERGED` at `4e3693eac9ac05d7f7bc0508644be92bbc720501f0ee66357adb46f48e63dca5`.
- **Artifacts Created or Modified** [SPEC-04C](specs/04-module-otp-gateway-spec.md).
- **Verified Checks & Command Outputs** `gh pr list --state all` reported `MERGED`. The merge commit matches the first-parent history of `origin/main`.
- **Key Decisions & Locked State** SPEC-04C specifies gateway isolation, idempotency, rate limits, and ambiguous provider timeout handling with bounded `local_id` lookup.
- **Next Active Step & Open Blockers** Short-link attribution appears in cycle 006.

## Cycle 006 — 2026-12-16 | SPEC-04D (Short links and click attribution)

- **Branch / PR / Merge SHA / Tag** `spec/spec-04d-shortlink-analytics`, [PR #2](https://github.com/mtmdi/sms-hub/pull/2), `MERGED` at `0d729e844961a36ee479fae039d0bea9794c9a6531d90a5e6249e70e58697867`.
- **Artifacts Created or Modified** [SPEC-04D](specs/04-module-shortlink-analytics-spec.md), [SPEC-03](specs/03-api-contracts-and-errors.md).
- **Verified Checks & Command Outputs** `gh pr list --state all` reported `MERGED`. The merge commit matches `origin/main` history. The SPEC-03 row for `API-OQ-01` records `Closed`.
- **Key Decisions & Locked State** SPEC-04D defines first-party click attribution and bot filtering. `API-OQ-01` permits the optional click token only for an allowlisted first-party Matomo destination.
- **Next Active Step & Open Blockers** OCR ingestion appears in cycle 007.

## Cycle 007 — 2026-12-17 | SPEC-04E (On-premises OCR)

- **Branch / PR / Merge SHA / Tag** `spec/spec-04e-ocr-ingestion`, [PR #3](https://github.com/mtmdi/sms-hub/pull/3), `MERGED` at `798407247efd481a5e833aa491c856d3be93eb9dd42f4aa6a68e2f6efe364165`.
- **Artifacts Created or Modified** [SPEC-04E](specs/04-module-ocr-ingestion-spec.md).
- **Verified Checks & Command Outputs** `gh pr list --state all` reported `MERGED`. The merge commit matches `origin/main` history.
- **Key Decisions & Locked State** SPEC-04E sections 2.1–2.3 define the `DBEAVER_GRID_12COL` format, staging and review, and the purge boundary.
- **Next Active Step & Open Blockers** Nonfunctional requirements appear in cycle 008.

## Cycle 008 — 2026-12-17 | SPEC-05 (Nonfunctional requirements)

- **Branch / PR / Merge SHA / Tag** `spec/spec-05-nfr-security-compliance`, [PR #4](https://github.com/mtmdi/sms-hub/pull/4), `MERGED` at `e1bd3626d5156dccac1334d7256abed99b2db26a130e02d9ad0dde4f11657192`.
- **Artifacts Created or Modified** [SPEC-05](specs/05-nfr-scale-security-compliance.md).
- **Verified Checks & Command Outputs** `gh pr list --state all` reported `MERGED`. The merge commit matches `origin/main` history.
- **Key Decisions & Locked State** SPEC-05 sections 1, 5, and 7 define runtime SLOs, trust boundaries, and telecom and privacy controls.
- **Next Active Step & Open Blockers** Pre-freeze cross-document synchronization appears in cycle 009.

## Cycle 009 — 2026-12-17 | CHORE-SPEC-SYNC (Pre-freeze contract synchronization)

- **Branch / PR / Merge SHA / Tag** `chore/spec-sync-pre-freeze`, [PR #5](https://github.com/mtmdi/sms-hub/pull/5), `MERGED` at `f5f174ad6c0ebd426369e7e3e8fd75f1cfa1bcb78fc78e55393c4a912ae678b4`.
- **Artifacts Created or Modified** [AGENTS.md](../AGENTS.md), [ADR-004](adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md), [ADR-006](adrs/ADR-006-onprem-ocr-printed-table-pipeline.md), [ADR-007](adrs/ADR-007-deployment-and-shortlink-edge-topology.md), [SPEC-01](specs/01-hld-architecture-and-adrs.md), [SPEC-02](specs/02-data-model-and-lifecycles.md), and [SPEC-03](specs/03-api-contracts-and-errors.md).
- **Verified Checks & Command Outputs** `gh pr list --state all` reported `MERGED`. `git rev-parse origin/main` returned this merge SHA when the ledger branch was created.
- **Key Decisions & Locked State** SPEC-02 and SPEC-03 align click-token projection, campaign overrides, and OCR purge. SPEC-03 adds HEIC/HEIF upload and OTP app ETag retrieval. AGENTS.md records the approved GitHub CLI merge workflow.
- **Next Active Step & Open Blockers** The SPEC-06 review branch appears in cycle 010.

## Cycle 010 — 2026-12-17 | SPEC-06 (Traceability, test plan, and final alignments)

- **Branch / PR / Merge SHA / Tag** `spec/spec-06-traceability-test-plan`, [PR #6](https://github.com/mtmdi/sms-hub/pull/6), `OPEN` and ready for review at head `6cdb1d842eb2c93f77dffe2aae634f38f7ebbcfabf9ebdc256a05fe741face24`. The PR listing returned a null merge commit.
- **Artifacts Created or Modified** The review branch adds [docs/specs/06-traceability-and-test-plan.md](https://github.com/mtmdi/sms-hub/blob/6cdb1d842eb2c93f77dffe2aae634f38f7ebbcfabf9ebdc256a05fe741face24/docs/specs/06-traceability-and-test-plan.md) and updates [ADR-007](adrs/ADR-007-deployment-and-shortlink-edge-topology.md), [SPEC-01](specs/01-hld-architecture-and-adrs.md), [SPEC-02](specs/02-data-model-and-lifecycles.md), [SPEC-04D](specs/04-module-shortlink-analytics-spec.md), [SPEC-04E](specs/04-module-ocr-ingestion-spec.md), and [SPEC-05](specs/05-nfr-scale-security-compliance.md).
- **Verified Checks & Command Outputs** `gh pr list --state all` reported `OPEN` and `isDraft=false`. `git diff --name-status origin/main...origin/spec/spec-06-traceability-test-plan` listed six modified files and one new file. `git ls-remote --tags origin` returned only the baseline tag and its peeled target.
- **Key Decisions & Locked State** Branch commit `7a300b077aefd15ddbc39d9e5fb7e0699c28999f18d4eaf230d023a31a0828c3` contains the token-width, Flow D retention, and `FAILED` OCR purge alignments. The test plan and these alignments are awaiting merge.
- **Next Active Step & Open Blockers** Supervisor review and approval of PR #6 precede the SPEC-06 merge and the specification-complete release tag.

## Cycle 011 — 2026-12-17 | CHORE-DOC-PROGRESS-LOG (Session handoff ledger)

- **Branch / PR / Merge SHA / Tag** `chore/add-progress-log-ledger` from `origin/main` at `f5f174ad6c0ebd426369e7e3e8fd75f1cfa1bcb78fc78e55393c4a912ae678b4`. PR pending creation at the ledger snapshot. [Find the progress log PR by branch](https://github.com/mtmdi/sms-hub/pulls?q=is%3Apr+head%3Achore%2Fadd-progress-log-ledger).
- **Artifacts Created or Modified** [docs/PROGRESS-LOG.md](PROGRESS-LOG.md) and [AGENTS.md](../AGENTS.md).
- **Verified Checks & Command Outputs** Pre-flight `git status --short` was empty. `gh auth status` reported active account `mtmdi` with the SSH Git protocol. `git rev-parse HEAD origin/main` returned the same SHA twice immediately after branch creation. The PR history query returned five merged PRs and one open PR.
- **Key Decisions & Locked State** AGENTS.md requires reading this ledger at session start and appending an English, evidence-backed entry at the end of each work cycle. The ledger was written before the commits and PR were created.
- **Next Active Step & Open Blockers** Submit the ledger PR for Supervisor review. The independent specification freeze still awaits the approved merge of [PR #6](https://github.com/mtmdi/sms-hub/pull/6).

## Cycle 012 — 2026-12-17 | CHORE-INFRA-TOPOLOGY-SYNC (Three-tier infrastructure topology alignment)

- **Branch / PR / Merge SHA / Tag** Branch `chore/infra-topology-ssh-hosts` from `main` at `a0b385e8fb99ab10e472a9b06c602394525994fdd331a18598954168c0c1cc9f` (where [PR #6](https://github.com/mtmdi/sms-hub/pull/6) merged at `f933c8b9ab545babbe4e3992cea8005087af9e9e9730f90db0cd3df6b61b2699`, [PR #7](https://github.com/mtmdi/sms-hub/pull/7) merged at `a0b385e8fb99ab10e472a9b06c602394525994fdd331a18598954168c0c1cc9f`, and annotated tag `v0.2.0-spec.complete` exists at `fc71f33b42a5ae0c5291409b4fd8887887571601410fd20ab0a0c48f25dd0492`). Implementation commits on this branch: `76f8ec13e206554f574d63fc0279c9e91521f59263afa5c19397f287d60aeb78` (`AGENTS.md`), `09b0be6043b17596cce2d533a8b22287c4ef186f0efe911206103e8a9995de70` (`ADR-002`, `ADR-007`, `SPEC-00`, `SPEC-01`, `SPEC-02`), and `362b0d522512308ce7fc2457189fd42b5f9b2102f5971cfdd7422611d5601359` (`SPEC-05`, `SPEC-06`). PR pending creation at this snapshot. Observed [PR #8](https://github.com/mtmdi/sms-hub/pull/8) (`feat/phase-1a-infra-db-migrations`, head `df1bb034eeeabebb4e7b20748e91c5c84ce2c41e0bab3fb01d6cbbd2f38e1a5b`) remains `OPEN` (`isDraft=false`) and untouched.
- **Artifacts Created or Modified** [AGENTS.md](../AGENTS.md), [ADR-002](adrs/ADR-002-primary-database-and-custom-attributes.md), [ADR-007](adrs/ADR-007-deployment-and-shortlink-edge-topology.md), [SPEC-00](specs/00-system-overview-and-glossary.md), [SPEC-01](specs/01-hld-architecture-and-adrs.md), [SPEC-02](specs/02-data-model-and-lifecycles.md), [SPEC-05](specs/05-nfr-scale-security-compliance.md), [SPEC-06](specs/06-traceability-and-test-plan.md), and [docs/PROGRESS-LOG.md](PROGRESS-LOG.md).
- **Verified Checks & Command Outputs** `audit_repo.py` exited 0 across all `SPEC-00..06` and `ADR-001..007`: `34` Mermaid diagrams (0 errors), `117` JSON blocks (0 errors), `193` relative links (0 errors), `6/6` `BG-*`, `6/6` `INV-*`, `40/40` `FR-*`, `152/152` `AC-*`, `56/56` `ERR-*`, `34/34` `NFR-*` (`missing=[]`, `orphans=[]`), `33` `SPEC-02` entities (`32` tables + `1` view) and `4` state machines intact. Stale-reference grep confirmed zero active legacy `/Users/ahmad/Desktop/work/crm`, secondary port `5433`, or server-wide `postgresql.conf`/`pg_hba.conf` mutation rules.
- **Key Decisions & Locked State** Finalized the three-tier topology: macOS `/Users/ahmad/Desktop/work/sms-hub` (retiring `/Users/ahmad/Desktop/work/crm`) for docs/specs/ADRs/Git governance; SSH host `SMS-hub` (`192.168.1.28`) strictly for running containerized application binaries (`api`, `redirector`, workers, `ocr-worker` in `ocr_isolated` with `egress=DENY ALL`, React `web`) and non-DB services (`RabbitMQ`, `redis-otp`, `redis-edge`, `MinIO`, `Matomo`) with no local Postgres container; and SSH host `postgress` (`192.168.1.27`) hosting `smshub_dev` and `smshub_prod` as separate logical databases inside the single existing PostgreSQL 16 instance with role-level isolation (`smshub_*_app`, `smshub_*_migrator`, `smshub_*_edge_ro` on `v_edge_short_links`), `CONNECTION LIMIT`/`statement_timeout` bounds, zero shared-cluster config edits, zero prod-to-dev PII copies, and shared-instance `k6` and `CP-01` (`smshub_dev`-only) guardrails. Recognized both Codex and Antigravity Hydrogen as authorized execution agents.
- **Next Active Step & Open Blockers** Supervisor review of topology PR -> align Phase 1A runtime compose for `SMS-hub` (remove local Postgres container) targeting `smshub_dev` on shared `postgress`.

## Cycle 013 — 2026-12-17 | RELEASE-V0.2.0-AND-PHASE-1A (Specification freeze and infrastructure)

- **Branch / PR / Merge SHA / Tag** [PR #6](https://github.com/mtmdi/sms-hub/pull/6) merged at `f933c8b9ab545babbe4e3992cea8005087af9e9e9730f90db0cd3df6b61b2699`. [PR #7](https://github.com/mtmdi/sms-hub/pull/7) merged at `a0b385e8fb99ab10e472a9b06c602394525994fdd331a18598954168c0c1cc9f`. The remote annotated tag `v0.2.0-spec.complete` is `fc71f33b42a5ae0c5291409b4fd8887887571601410fd20ab0a0c48f25dd0492` and peels to the PR #7 merge commit, the base of `feat/phase-1a-infra-db-migrations`. The Phase 1A PR is pending creation at this snapshot. [Find the Phase 1A PR by branch](https://github.com/mtmdi/sms-hub/pulls?q=is%3Apr+head%3Afeat%2Fphase-1a-infra-db-migrations).
- **Artifacts Created or Modified** `5503e1ede114de70546e2fcc2db72fdcf0f4472ee9d57dc749698fd0b34c7a94` adds `.env.example`, `docker-compose.yml`, `infra/postgres/init/01-roles.sql`, `infra/rabbitmq/rabbitmq.conf`, `infra/rabbitmq/definitions.json`, and `infra/minio/init-bucket.sh`. `4a24191c82bef0734c1e98bf93f4682442234d7be1ae1f038a134791fa4ece1f` adds `db/migrations/001_phase1a_schema.up.sql`, `db/migrations/001_phase1a_schema.down.sql`, `db/seeds/01_iran_provinces_cities.sql`, and `db/seeds/02_ocr_lookup_dictionaries.sql`. `30a2c5407b67e84f1d82e07b51b81aa4b0c79c14bbbcbc3db4c9a413e3773558` adds `Makefile` and `scripts/verify-phase1a.sh`. This entry appends to `docs/PROGRESS-LOG.md`.
- **Verified Checks & Command Outputs** `gh pr view` reported `MERGED` for both approved PRs. `git ls-remote` confirmed the tag object and peeled commit. `make verify-phase1a` passed Compose parsing, the four network declarations, six RabbitMQ queues and six DLQs, 32 logical tables, one view, 97 exact index statements, four monthly partition parents, and six outbox lanes. Docker Desktop startup timed out and the CLI reported a missing daemon socket, so the live container checks were skipped.
- **Verified Native PostgreSQL Checks** PostgreSQL 16.11 passed `psql -X -v ON_ERROR_STOP=1` up/down/up and two seed runs, each with 31 provinces and 70 cities. Catalog checks found 16 monthly leaves and six outbox leaves. `EXPLAIN ANALYZE` used the active contact GIN index and the edge projection's key index, and pruned three of four click partitions. `smshub_edge_ro` read `v_edge_short_links` and received `permission denied for table contacts`. The disposable PITR drill restored the row before the named target, excluded the later row, and verified a one-minute archive timeout.
- **Key Decisions & Locked State** SPEC-02's projection exposes five columns without direct contact identifiers. The purge constraint includes `FAILED` as specified in the freeze alignment and Phase 1A brief. MinIO builds from pinned upstream source because the public community image lookups failed. The seven-day object rule applies to the abandoned prefix. The application must mark abandonment and perform immediate terminal purge. OTP AOF is enabled for local Phase 1A on temporary storage. Disable AOF before accepting OTP envelopes under `NFR-SCALE-003`.
- **Next Active Step & Open Blockers** Submit Phase 1A for Supervisor review. Run the live Docker verification for the Redis policies, broker bulkhead, MinIO policy, and OCR egress when a daemon is available. The full `CP-01` target-volume latency gate remains pending. After review, Phase 1B covers OpenAPI 3.1, sqlc, and Go/Python/React scaffolds.

## Cycle 014 — 2026-12-17 | PHASE-1A-POSTGRESS-ALIGN (PR #8 alignment to SMS-hub and shared postgress)

- **Branch / PR / Merge SHA / Tag** `feat/phase-1a-infra-db-migrations`, [PR #8](https://github.com/mtmdi/sms-hub/pull/8) (`OPEN`, `isDraft=false`). Follow-up commits on this branch: `b69e6c7a3150ac860e1e798a9e94538cef34accd12ea287d132d6794a91d2d67` (Compose, `.env.example`, DBA bootstrap), `fd959169e5a144c4b14476e4682aaa061417537c48bcbe0a4c0fafe659b685aa` (parameterized SQL roles and non-superuser migration flow), and `dca4676881a4d48d5b7abd9c256895c71d2ee34cdfd92bb7c6baac981ede72ff` (`Makefile` guard and `verify-phase1a.sh`). Note: topology PR [#9](https://github.com/mtmdi/sms-hub/pull/9) (`chore/infra-topology-ssh-hosts`) was still `OPEN` at this snapshot, before the `origin/main` merge in the subsequent cycle.
- **Artifacts Created or Modified** [docker-compose.yml](../docker-compose.yml), [.env.example](../.env.example), removed `infra/postgres/init/01-roles.sql`, added [01_smshub_dev_db_and_roles.sql](../infra/postgres/bootstrap/01_smshub_dev_db_and_roles.sql), [001_phase1a_schema.up.sql](../db/migrations/001_phase1a_schema.up.sql), [02_ocr_lookup_dictionaries.sql](../db/seeds/02_ocr_lookup_dictionaries.sql), [Makefile](../Makefile), [verify-phase1a.sh](../scripts/verify-phase1a.sh), and [docs/PROGRESS-LOG.md](PROGRESS-LOG.md).
- **Verified Checks & Command Outputs** `make verify-phase1a` exited 0: passed static Compose validation (`0` local `postgres` service, `0` `postgres_data`/`pg_data` volumes, `4` networks with `core_internal` and `ocr_isolated` internal), `6` RabbitMQ queues + `6` DLQs against `SPEC-05`, `32` tables / `1` PII-free view (`v_edge_short_links`) / `97` exact indexes / `4` range parents / `6` outbox lanes against `SPEC-02`, non-invasive bootstrap validation, and negative self-test of `make check-dev-db-guard` (rejected `smshub_prod` and non-`smshub_dev` DSNs, accepted `smshub_dev`). Live `CP-01` (`RUN_LIVE_DB_CHECK=1`) and `SMS-hub` runtime (`RUN_LIVE_INFRA_CHECK=1`) checks remain skipped on macOS until DBA bootstrap and `SMS-hub` execution.
- **Key Decisions & Locked State** Removed the local `postgres` container from `docker-compose.yml` so `SMS-hub` (`192.168.1.28`) runs only non-DB supporting services. Added non-invasive DBA bootstrap `01_smshub_dev_db_and_roles.sql` for shared single-instance `postgress` (`192.168.1.27`) with `smshub_dev_migrator`, `smshub_dev_app`, and `smshub_dev_edge_ro` (with `REVOKE CONNECT ... FROM PUBLIC`, per-role `CONNECTION LIMIT` and `statement_timeout`, zero shared-cluster config edits). Parameterized `edge_ro_role` and `app_role` in SQL migrations/seeds and enforced `check-dev-db-guard` in `Makefile` before migrations/seeds.
- **Next Active Step & Open Blockers** Merge `origin/main` (after PR #9 merge) into `feat/phase-1a-infra-db-migrations` and run post-merge verification.

## Cycle 015 — 2026-12-17 | PR-MERGE-9-AND-PHASE-1A-ALIGN (PR #9 merge and PR #8 post-merge sync)

- **Branch / PR / Merge SHA / Tag** Supervisor-approved [PR #9](https://github.com/mtmdi/sms-hub/pull/9) (`chore/infra-topology-ssh-hosts`) `MERGED` into `main` at `22f03b7d2f66d8067857fc004a0c6a44f383be7813898f9b448fbba3bfe614f0`, with remote and local `chore/infra-topology-ssh-hosts` deleted cleanly. Updated `origin/main` merged (`--no-ff`, zero rebase/amend) into `feat/phase-1a-infra-db-migrations` ([PR #8](https://github.com/mtmdi/sms-hub/pull/8), `OPEN`, `isDraft=false`) at merge commit `2ba58cdee30d7409c4e047c977bd3c7cb33192179dff68712e810793c83cd922`.
- **Artifacts Created or Modified** [docs/PROGRESS-LOG.md](PROGRESS-LOG.md) (conflict resolved keeping `origin/main` `Cycle 012` intact and renumbering PR #8's earlier entries to `Cycle 013` and `Cycle 014`, then appending `Cycle 015`). All Phase 1A aligned files from `Cycle 014` (`docker-compose.yml`, `.env.example`, `infra/postgres/bootstrap/01_smshub_dev_db_and_roles.sql`, `db/migrations/001_phase1a_schema.up.sql`, `db/seeds/02_ocr_lookup_dictionaries.sql`, `Makefile`, `scripts/verify-phase1a.sh`) remain in sync with merged `main`.
- **Verified Checks & Command Outputs** Post-merge `make verify-phase1a` exited 0 (`0` local `postgres` service/volume, `4` networks, `6` RabbitMQ queues + `6` DLQs, `32` tables, `1` view, `97` exact indexes, non-invasive bootstrap check, and `smshub_prod` negative guard test pass). `audit_repo.py` exited 0 across merged `SPEC-00..06` and `ADR-001..007` (`34` Mermaid diagrams, `117` JSON blocks, `193` relative links, `6/6` BG, `6/6` INV, `40/40` FR, `152/152` AC, `56/56` ERR, `34/34` NFR). Live `CP-01` (`RUN_LIVE_DB_CHECK=1`) and `SMS-hub` runtime (`RUN_LIVE_INFRA_CHECK=1`) checks await DBA bootstrap on `postgress` and execution on `SMS-hub`.
- **Key Decisions & Locked State** `main` now locks the three-tier topology (`macOS` `/Users/ahmad/Desktop/work/sms-hub` docs + `SMS-hub` `192.168.1.28` app runtime + shared single-instance `postgress` `192.168.1.27`), and `feat/phase-1a-infra-db-migrations` (PR #8) is cleanly synced with `origin/main` and ready for Supervisor review.
- **Next Active Step & Open Blockers** Supervisor review and merge approval for PR #8 -> run `infra/postgres/bootstrap/01_smshub_dev_db_and_roles.sql` once on `postgress` and execute `RUN_LIVE_DB_CHECK=1 RUN_LIVE_INFRA_CHECK=1 make verify-phase1a` from `SMS-hub` -> Phase 1B.

## Cycle 016 — 2026-12-18 | PR-MERGE-8-AND-PHASE-1B (PR #8 merge and Phase 1B contracts and scaffolds)

- **Branch / PR / Merge SHA / Tag** Supervisor-approved [PR #8](https://github.com/mtmdi/sms-hub/pull/8) (`feat/phase-1a-infra-db-migrations`) `MERGED` into `main` at `3b2d44078b89e75e6d8a43c395e2f1720ef1c3aa9e75f1ee327c0c8de48203e6`, with local and remote `feat/phase-1a-infra-db-migrations` deleted cleanly. Implemented Phase 1B on scoped branch `feat/phase-1b-contracts-scaffolds` from `main` (`3b2d44078b89e75e6d8a43c395e2f1720ef1c3aa9e75f1ee327c0c8de48203e6`); PR pending creation and merge (`PR: pending merge`).
- **Artifacts Created or Modified** Commit `812eb6c00df9c5ec1baa1db1fcbdae3e8ced89f6e189a4b635cef145f2c6bc90` added [contracts/openapi.yaml](../contracts/openapi.yaml) and [contracts/asyncapi-queues.yaml](../contracts/asyncapi-queues.yaml). Commit `22c831d162ef90866eb9bf6ecb7dc25d6408124efe2ecf677753b8e7775cb61d` added [sqlc.yaml](../sqlc.yaml), `db/queries/{edge_shortlinks,health,geo}.sql`, [go.mod](../go.mod), isolated Go entrypoints under `cmd/{api,redirector,worker-otp,worker-bulk,worker-analytics}/main.go`, `internal/platform/{config,logger,httpx,db}` (including `internal/platform/db/sqlcgen/*`), `internal/ports/{sms_provider,analytics_tracker}.go`, and `internal/modules/*/.gitkeep`. Commit `70a88e762f70134cf5ab58f1077da6758745cf10701330f279bf8b3b51d8cf14` added `services/ocr-worker/*`. Commit `a3086868902854bf99ec27cc96528c5c830202d8c2d9291866812aa91fa740df` added `web/*` (`dir="rtl"`, `lang="fa"`, `dashboard-design` semantic tokens). Commit `940b53e760b940e436f4c35f5fc9e4e46bee47534a4755aa4f9aca9b89cbad8d` added [docker-compose.apps.yml](../docker-compose.apps.yml), [Makefile](../Makefile) Phase 1B targets, and [scripts/verify-phase1b.sh](../scripts/verify-phase1b.sh). Appended `Cycle 016` to [docs/PROGRESS-LOG.md](PROGRESS-LOG.md).
- **Verified Checks & Command Outputs** `make verify-phase1a` exited 0 (`32` tables, `1` view, `97` exact indexes, `0` local Postgres). `make verify-phase1b` exited 0 on macOS: OpenAPI `3.1.0` (`51` operations, `56/56` `ERR-*` codes, `0` broken `$ref`s), AsyncAPI `2.6.0` (`12` channels matching `infra/rabbitmq/definitions.json`), zero-PII `v_edge_short_links` + `cmd/redirector` import isolation, `docker-compose.apps.yml` (`0` Postgres, `ocr_isolated`-only `ocr-worker`, `edge_ro`-only `redirector`), `python3 -m unittest` (`4` passed in `services/ocr-worker/tests`), and `web/` `tsc --noEmit` + `vite build` (`79 modules transformed`). Skipped on macOS due to missing local binaries: `go vet`/`go build`/`go test -race`, `sqlc generate`, `docker compose config --quiet`, and `pytest`.
- **Key Decisions & Locked State** Preserved all frozen Phase 1A infrastructure/migration files untouched (`docker-compose.yml`, `infra/postgres/*`, `db/migrations/*`, `docs/specs/*`, `docs/adrs/*`). Go `sqlcgen` files in `internal/platform/db/sqlcgen/*` mirror `sqlc` v2 (`pgx/v5`) signatures without `go.sum` or binary compilation yet on macOS; `go mod tidy`, `go vet/build/test -race`, and `sqlc generate` (noting `psql` backslash directives `\if`/`\set` in `db/migrations/001_phase1a_schema.up.sql`) await a Go/`sqlc` toolchain host.
- **Next Active Step & Open Blockers** Supervisor review of Phase 1B PR -> validate `go mod tidy`, `go vet ./...`, `go build ./...`, `go test -race ./...`, `sqlc` SQL-parser compatibility against `db/migrations/001_phase1a_schema.up.sql` `psql` directives, and `docker compose -f docker-compose.yml -f docker-compose.apps.yml config --quiet` on CI/`SMS-hub` -> Phase 2.

## Cycle 017 — 2026-12-18 | PHASE-1B-SQLC-GO-CI-FIX (sqlc generation, Go race verification, and GitHub CI workflow on PR #10)

- **Branch / PR / Merge SHA / Tag** Scoped branch `feat/phase-1b-contracts-scaffolds` ([PR #10](https://github.com/mtmdi/sms-hub/pull/10), `PR: pending merge`, `isDraft=false`), follow-up remediation commits appended without rebase or force push.
- **Artifacts Created or Modified** Commit `541cd3909c873f024013a2b1aa936831b92e7eb3d0a4edb3b5c7974af42caa97` separated `psql` directives and parameterized role grants from [db/migrations/001_phase1a_schema.up.sql](../db/migrations/001_phase1a_schema.up.sql) into [db/grants/01_apply_role_grants.sql](../db/grants/01_apply_role_grants.sql) and aligned [Makefile](../Makefile) and [scripts/verify-phase1a.sh](../scripts/verify-phase1a.sh). Commit `eafd553623a39c1235c039a62051be1405f4fd988fcaa4845654b3901cda95b2` ran `sqlc generate` (`v1.31.1`) across `internal/platform/db/sqlcgen/*`, produced [go.sum](../go.sum) via `go mod tidy`, and replaced `slog.GroupAttrs` with `slog.Attr{Value: slog.GroupValue(...)}` in [internal/platform/logger/logger.go](../internal/platform/logger/logger.go) for `go 1.23` compatibility. Commit `fb1bd6d755d4104f9f7d6c2693106c74871d25408ae3a37055c6ae7fe44362f0` added [.github/workflows/ci.yml](../.github/workflows/ci.yml) (SHA-256 safe `actions/checkout@v4` ref, Compose, `sqlc` drift, Go `vet`/`build`/`test -race`, Python OCR, Web checks) and updated [scripts/verify-phase1b.sh](../scripts/verify-phase1b.sh). Verified `services/ocr-worker/src/ocr_worker/__init__.py` exists with double underscores. Appended `Cycle 017` to [docs/PROGRESS-LOG.md](PROGRESS-LOG.md).
- **Verified Checks & Command Outputs** `sqlc generate -f sqlc.yaml` (`v1.31.1`) exited 0 with `0` drift in `internal/platform/db/sqlcgen`. `go mod tidy && go vet ./... && go build ./... && go test -race -v ./...` (`go1.27.5 darwin/arm64`) exited 0 across all `5` binaries under `cmd/*` and passed unit tests in `internal/platform/{config,httpx,logger}`. `make verify-phase1a` exited 0 (`32` tables, `1` view, `97` indexes, pure SQL migration check, separate grants check, `smshub_prod` guard negative self-test). `make verify-phase1b` exited 0 (`51` OpenAPI ops, `56/56` `ERR-*` codes, `12` AsyncAPI channels, PII-free `VEdgeShortLink`, `4` Python `unittest` cases, Web `tsc --noEmit` + `vite build`, `sqlc` zero-drift, Go `vet`/`build`/`test -race`).
- **Key Decisions & Locked State** Separating `psql` backslash directives into `db/grants/01_apply_role_grants.sql` preserves 100% pure PostgreSQL DDL in `db/migrations/` for `sqlc` while keeping parameterized `:app_role` / `:edge_ro_role` least-privilege grants for `postgress`. All frozen `docs/specs/*`, `docs/adrs/*`, `AGENTS.md`, `.githooks/*`, `docker-compose.yml`, and `infra/postgres/*` files remained untouched.
- **Next Active Step & Open Blockers** Push remediation commits and verify green GitHub Actions CI run on PR #10 -> Supervisor review and merge approval for PR #10 -> Phase 2.

## Cycle 018 — 2026-12-18 | PR-MERGE-10-AND-PHASE-2 (PR #10 merge and Phase 2 pure Go core domain engines)

- **Branch / PR / Merge SHA / Tag** Supervisor-approved [PR #10](https://github.com/mtmdi/sms-hub/pull/10) (`feat/phase-1b-contracts-scaffolds`) `MERGED` into `main` at `6ccafb81406ac17c098372fc2bc0e499d4f5ec125f4ef86381b1824b5284c655`, with local and remote `feat/phase-1b-contracts-scaffolds` deleted cleanly. Implemented Phase 2 on scoped branch `feat/phase-2-go-core-domain` from `main` (`6ccafb81406ac17c098372fc2bc0e499d4f5ec125f4ef86381b1824b5284c655`); PR pending creation and merge (`PR: pending merge`).
- **Artifacts Created or Modified** Commit `2922313e4f2ad6c8390ec8e7601365f46d5fac8b999f8d816ff5f79268c047fd` added `internal/domain/{phone,nationalcode,jalali}` and golden `testdata/vectors.json`. Commit `e2312ad741ff8d9eb6f5001697bbd5d16a6ad25f7551fb164e4aef9a437f9112` added `internal/domain/smsparts` (`smsparts.go`, `smsparts_test.go`, `testdata/vectors.json`). Commit `b51578e145d39b97484e26e0709c50ff10343f9146951cc1b0eb0e21b89ed1bf` added `internal/domain/filterast` (`ast.go`, `compiler.go`, `filterast_test.go`, `testdata/{valid,invalid}_vectors.json`). Commit `bdb073aa427ef86f2b4cd22cbd938c6e3d66135b6ef0218a032d4af4904707e9` added `internal/domain/{shortener,botfilter}`. Commit `79bd4994ac4d0639a2cf511e5ae2f814d2a9a366e416ce482cec5ac8ee240087` added `test-domain` to [Makefile](../Makefile) and wired it into [.github/workflows/ci.yml](../.github/workflows/ci.yml). Appended `Cycle 018` to [docs/PROGRESS-LOG.md](PROGRESS-LOG.md).
- **Verified Checks & Command Outputs** `make test-domain` exited 0 (`95.3%` total coverage across `./internal/domain/...` with `-race`: `botfilter 100.0%`, `filterast 92.9%`, `jalali 98.9%`, `nationalcode 100.0%`, `phone 95.3%`, `shortener 100.0%`, `smsparts 100.0%`; `FuzzNormalizePhone` ran `958,352` execs in `3s` PASS; `FuzzCompileFilterAST` ran `217,650` execs in `3s` PASS). `go vet ./...`, `go build ./...`, `make verify-phase1a`, and `make verify-phase1b` all exited 0.
- **Key Decisions & Locked State** All 7 domain packages under `internal/domain/*` use Go stdlib only, inject `time.Time` explicitly without internal `time.Now()`, match `SPEC-04A/04B/04D/04E` and `001_phase1a_schema.up.sql` columns (`contacts`, `birth_date`, `birth_year`, `contact_tags`, `tags`, `click_events`, `is_suspected_bot`, `campaign_recipients`, `sms_dispatch_attempts`) cleanly, and include golden `testdata/*.json` vectors reusable in Phase 6 Python OCR parity tests. Zero frozen files modified.
- **Next Active Step & Open Blockers** Push `feat/phase-2-go-core-domain`, open PR #11, and verify green GitHub Actions CI -> Supervisor review and merge approval for PR #11 -> Phase 3.

## Cycle 019 — 2026-12-18 | PR-MERGE-11-AND-PHASE-3 (PR #11 merge and Phase 3 OTP Gateway + Asanak adapter)

- **Branch / PR / Merge SHA / Tag** Supervisor-approved [PR #11](https://github.com/mtmdi/sms-hub/pull/11) (`feat/phase-2-go-core-domain`) `MERGED` into `main` at `920bba31421aaef0f5fc087e033d5797c3fe528a92a4e478026ca915a10fdc47`, with local and remote `feat/phase-2-go-core-domain` deleted cleanly. Implemented Phase 3 on scoped branch `feat/phase-3-otp-gateway-asanak` from `main` (`920bba31421aaef0f5fc087e033d5797c3fe528a92a4e478026ca915a10fdc47`); PR pending creation and merge (`PR: pending merge`).
- **Artifacts Created or Modified** Commit `5b9188abac19944f20a766cdafc009134724120ee5d3ae2dbfba5fb11a1f3930` added `db/queries/{auth,otp,providers}.sql` and regenerated `internal/platform/db/sqlcgen/*`. Commit `92014f7dade1dbd64a64df0434bf918ace8cf281bb22bdade837b5c8886710c3` extended [internal/ports/sms_provider.go](../internal/ports/sms_provider.go) (`ProviderAsanak`, `SupportsLocalIDLookup`, `LookupByLocalID`) and added `internal/adapters/sms/asanak/` (including [DOC_WIRE_CONTRACT.md](../internal/adapters/sms/asanak/DOC_WIRE_CONTRACT.md) verified against live `https://asanak.com/api-docs/sms/*` docs) plus deterministic `internal/adapters/sms/mock/`. Commit `0d01ced7f6c42d6992ca05ce6e25d3da070b9561f1ec5f33159694c984b5278e` added `internal/modules/auth/*`, `internal/platform/httpx/etag.go`, `internal/platform/cache/otp_store.go` (Lua anti-pumping + idempotency + AEAD token sealing), `internal/platform/broker/rabbitmq.go`, and OTP env settings in `internal/platform/config/config.go`. Commit `fa74c438157ef8e0e23c212fe4148395ccc43f02741814e1c0d001dd1ecb2e00` implemented `internal/modules/otp/{circuit_breaker,repository,postgres_repo,service,http,otp_test}.go` and wired `cmd/api/main.go` and `cmd/worker-otp/main.go`. Commit `2b308c26725db2e53fe26fb56c525a6d087c406ce0612b8285c1c74af79b34ef` added `make test-otp` to [Makefile](../Makefile) and [.github/workflows/ci.yml](../.github/workflows/ci.yml). Appended `Cycle 019` to [docs/PROGRESS-LOG.md](PROGRESS-LOG.md).
- **Verified Checks & Command Outputs** `sqlc generate -f sqlc.yaml && git diff --exit-code internal/platform/db/sqlcgen` exited 0 (`v1.31.1`, zero drift). `go vet ./... && go build ./...` exited 0 across all 5 `cmd/*` binaries. `make test-otp` exited 0 across `asanak` (`3` test suites / `12` error cases + timeout), `mock` (`1`), `auth` (`2`), `otp` (`5` E2E/failover/breaker/rate-limit/quiet-hours tests), `broker` (`1`), `cache` (`2`), `config` (`4`), `httpx` (`2`), `logger` (`1`) with `-race`. `make test-domain` exited 0 (`95.3%` coverage + fuzz PASS), and `make verify-phase1a && make verify-phase1b` exited 0.
- **Key Decisions & Locked State** Live Asanak v2rest docs (`2026-12-18`) confirm `username`/`password` JSON auth, `09...` phone format, `/sendsms`, `/template`, `/msgstatus`, `/getrialcredit`, and **no** client `udid`/`local_id` lookup (`SupportsLocalIDLookup() == false`). Promotional lines are rejected on OTP admission/dispatch, same-account credit/auth failures skip redundant Secondary retry and alert, and plaintext OTP codes are never persisted or logged. Frozen files (`docs/specs/*`, `docs/adrs/*`, `AGENTS.md`, `.githooks/*`, `docker-compose*.yml`, `db/migrations/*`, `db/grants/*`, `contracts/*`, `cmd/redirector/*`) remained untouched.
- **Next Active Step & Open Blockers** Push `feat/phase-3-otp-gateway-asanak`, open PR #12, verify green GitHub Actions CI -> note before live Asanak DB seeding on `postgress`: `db/migrations/001_phase1a_schema.up.sql` `sms_providers_provider_code_check` constraint currently lacks `'ASANAK'` -> Supervisor review of PR #12 -> Phase 4.


## Cycle 020 — 2026-12-18 | PR-MERGE-12-AND-ASANAK-ENUM-PR13 (PR #12 merge and ASANAK provider_code enum migration)

- **Branch / PR / Merge SHA / Tag** Supervisor-approved [PR #12](https://github.com/mtmdi/sms-hub/pull/12) (`feat/phase-3-otp-gateway-asanak`) `MERGED` into `main` at `5e1ad662fee551d22d3d983609c30b750323dfe4ae9d0e12a68e370496f1a6d9`, with local and remote `feat/phase-3-otp-gateway-asanak` deleted cleanly. Implemented incremental ASANAK enum alignment on scoped branch `feat/add-asanak-provider-enum` from `main` (`5e1ad662fee551d22d3d983609c30b750323dfe4ae9d0e12a68e370496f1a6d9`); PR pending creation and merge (`PR: pending merge`).
- **Artifacts Created or Modified** Commit `8dd22a80a69bb307029a2135f30cbc0f59f7d34a07205bfae79fcc918b9ab9b9` added pure PostgreSQL 16 migrations [002_add_asanak_provider_code.up.sql](../db/migrations/002_add_asanak_provider_code.up.sql) and [002_add_asanak_provider_code.down.sql](../db/migrations/002_add_asanak_provider_code.down.sql), enforced locale-deterministic ascending `migrate-up` and reverse-descending `migrate-down` ordering in [Makefile](../Makefile), and added `002` checks to [scripts/verify-phase1a.sh](../scripts/verify-phase1a.sh). Commit `2dd8bdd7f853322c715172aff1f32e8f72aca863a9a73c0f49afd2f15130cecd` added `ASANAK` (`ProviderCode`) and `asanak` (`ProviderSlugPath`) in [contracts/openapi.yaml](../contracts/openapi.yaml). Commit `21a1e594283280c4f158048645523154d0014f9961b56989c3d247795edc5c13` aligned `provider_code` in [SPEC-02](02-data-model-and-lifecycles.md) and `provider_slug`/`provider_used` in [SPEC-03](03-api-contracts-and-errors.md). Appended `Cycle 020` to [docs/PROGRESS-LOG.md](PROGRESS-LOG.md).
- **Verified Checks & Command Outputs** `sqlc generate -f sqlc.yaml && git diff --exit-code internal/platform/db/sqlcgen` exited 0 (`v1.31.1`, zero drift). `make verify-phase1a` exited 0 (`0` Postgres containers, `32` tables, `1` view, `97` indexes, migration `002` `ASANAK` up/down + `LC_ALL=C` order verified, `smshub_prod` guard negative self-test passed). `make verify-phase1b` exited 0 (`51` OpenAPI ops, `56` `ERR-*` codes, `0` broken `$refs`, `12` AsyncAPI channels, Python OCR `4/4` tests, Web `tsc` + `vite build`). `go vet ./... && go build ./...`, uncached `go test -race -count=1 ./internal/adapters/sms/... ./internal/modules/auth/... ./internal/modules/otp/... ./internal/platform/...`, and `make test-domain` (`95.3%` coverage + `FuzzNormalizePhone`/`FuzzCompileFilterAST`) exited 0. Repo-wide doc audit passed across `18` files (`34` Mermaid blocks, `117` JSON blocks / `0` errors, `193` relative links / `0` broken, `SPEC-06` `FR=40/40`, `NFR=34/34`, `ERR=56/56`, `BG=6/6`, `INV=6/6`).
- **Key Decisions & Locked State** Preserved historical `db/migrations/001_phase1a_schema.{up,down}.sql` untouched and extended `public.sms_providers.sms_providers_provider_code_check` incrementally via pure SQL migration `002` (`KAVENEGAR`, `MELIPAYAMAK`, `FARAZSMS_IPPANEL`, `SMS_IR`, `GHASEDAK`, `ASANAK`) with clean reversible `.down.sql` and zero `psql` directives. Frozen paths (`001_phase1a_schema.*.sql`, `db/grants/*`, `docker-compose*.yml`, `infra/*`, `AGENTS.md`, `.githooks/*`, `internal/domain/*`, `cmd/redirector/*`, `services/ocr-worker/*`, `web/*`) remained untouched.
- **Next Active Step & Open Blockers** Supervisor review of PR #13 -> live CP-01/CP-02 verification on `postgress` & `SMS-hub` -> Phase 4 (Go Extensible CRM & Segmentation).

## Cycle 021 — 2026-12-25 | FIX-CP01-COMPOSE-ENV-PR14 (Compose and environment parsing)

- **Branch / PR / Merge SHA / Tag** `fix/cp01-compose-env-and-dockerfiles` based on `cb6718b4a2efa238c1cebe2051a752052e9f9993a910e19129292e2f6b7bd7ec`. PR pending creation and merge.
- **Artifacts Created or Modified** `801b6e366c68166679634451d325aee37c81b23dc66945b08fd19dd06b5d35a2` added `Dockerfile` and `infra/minio/Dockerfile` and modified `docker-compose.yml` and `docker-compose.apps.yml`. `3bb83b601fa270ad2a8528d22f195355dea274c08521950f3566581173cb1ff7` modified `.env.example`, `Makefile` and `scripts/verify-phase1a.sh`. `51e060dcfa7078d2e571ecf840eb70f5f99ede87700c79a11a7fcc7b67709554` added Asanak environment mappings. `6b259f4f6e1a9f4f6becb27c97fab9570cf88ce8d8b087cb7d4b96a2c046200b` hardened parser failure handling and limited Docker build inputs. This entry appends `docs/PROGRESS-LOG.md`.
- **Verified Checks & Command Outputs** `make verify-phase1a` passed both quoted and unquoted ampersand DSN checks, database guard checks, and the 32-table, one-view, 97-index audit. `make verify-phase1b` passed OpenAPI 51 operations, 56 errors, 12 AsyncAPI channels, sqlc drift, OCR 4/4 tests, web build and Go race tests. `make test-domain` passed with 95.3% coverage and both fuzz tests. `make test-otp` passed. Combined `docker compose config --quiet` passed.
- **Key Decisions & Locked State** Local Docker daemon was unavailable, so image builds remain unverified. The environment parser treats assignments as data and quotes exports. No frozen paths were modified.
- **Next Active Step & Open Blockers** Open PR for Supervisor review and verify GitHub Actions. Build container images on a host with a running Docker daemon.

## Cycle 022 — 2026-12-25 | FIX-RABBITMQ-DEFS-PR15 (RabbitMQ definitions split)

- **Branch / PR / Merge SHA / Tag** PR #14 merged into main at . Branch  starts from that commit. PR pending creation and merge.
- **Artifacts Created or Modified** Commit  changed  and PASS RabbitMQ definition split: otp and core, 6 queues and 6 DLQs, source unchanged
PASS: quoted and unquoted DSNs retain ampersands
INFO: Docker CLI not found; using pure-stdlib Python Compose structural validator.
PASS static: 0 local Postgres services, 4 networks, 6 queues, 6 DLQs, 32 tables, 1 view, 97 exact indexes, 4 range parents, 6 outbox lanes, non-invasive bootstrap
PASS guard negative self-test: rejects smshub_prod and non-smshub_dev DSNs, accepts smshub_dev
SKIP live DB: set RUN_LIVE_DB_CHECK=1 (targeting smshub_dev on postgress after DBA bootstrap) to run live CP-01 checks.
SKIP live SMS-hub runtime: set RUN_LIVE_INFRA_CHECK=1 on SMS-hub to verify live containers and ocr_isolated egress.. This entry appends .
- **Verified Checks & Command Outputs** DOCKER="docker" PSQL="psql" PYTHON="python3" ./scripts/verify-phase1a.sh
PASS RabbitMQ definition split: otp and core, 6 queues and 6 DLQs, source unchanged
PASS: quoted and unquoted DSNs retain ampersands
INFO: Docker CLI not found; using pure-stdlib Python Compose structural validator.
PASS static: 0 local Postgres services, 4 networks, 6 queues, 6 DLQs, 32 tables, 1 view, 97 exact indexes, 4 range parents, 6 outbox lanes, non-invasive bootstrap
PASS guard negative self-test: rejects smshub_prod and non-smshub_dev DSNs, accepts smshub_dev
SKIP live DB: set RUN_LIVE_DB_CHECK=1 (targeting smshub_dev on postgress after DBA bootstrap) to run live CP-01 checks.
SKIP live SMS-hub runtime: set RUN_LIVE_INFRA_CHECK=1 on SMS-hub to verify live containers and ocr_isolated egress. passed the actual Compose Python splitter for OTP and core, with six primary queues, six DLQs, and matching vhosts, exchanges and bindings. DOCKER="docker" PYTHON="python3" RUBY="ruby" NPM="npm" GO="go" SQLC="sqlc" ./scripts/verify-phase1b.sh
==> [Phase 1B] Step 1 & 2: Validating contracts/openapi.yaml and contracts/asyncapi-queues.yaml...
PASS: OpenAPI 3.1 (51 ops, 56 ERR-* codes, 0 broken refs) & AsyncAPI (12 channels matching definitions.json)
==> [Phase 1B] Step 3: Validating sqlc.yaml, zero-PII v_edge_short_links queries, and cmd/redirector import isolation...
PASS: sqlc.yaml, zero-PII v_edge_short_links queries/models, and cmd/redirector import bulkhead
==> [Phase 1B] Step 4: Validating docker-compose.apps.yml network & zero-Postgres isolation...
PASS: docker-compose.apps.yml enforces 0 Postgres, ocr_isolated-only ocr-worker, and edge_ro-only redirector
SKIP: docker CLI not installed on this host; compose CLI merge skipped
PASS: sqlc generate produced zero drift in internal/platform/db/sqlcgen
==> [Phase 1B] Step 5: Running zero-egress Python OCR worker tests...
==> [Phase 1B] Step 6: Validating Persian RTL & dashboard-design tokens in web/...
PASS: web/index.html RTL and dashboard-design CSS tokens
vite v5.4.21 building for production...
transforming...
✓ 79 modules transformed.
rendering chunks...
computing gzip size...
dist/index.html                   0.48 kB │ gzip:  0.36 kB
dist/assets/index-BeRbSV9F.css    8.05 kB │ gzip:  2.49 kB
dist/assets/index-BTOnlpKh.js   197.30 kB │ gzip: 63.64 kB
✓ built in 464ms
PASS: web typecheck and production Vite build
?   	github.com/mtmdi/sms-hub/cmd/api	[no test files]
?   	github.com/mtmdi/sms-hub/cmd/redirector	[no test files]
?   	github.com/mtmdi/sms-hub/cmd/worker-analytics	[no test files]
?   	github.com/mtmdi/sms-hub/cmd/worker-bulk	[no test files]
?   	github.com/mtmdi/sms-hub/cmd/worker-otp	[no test files]
ok  	github.com/mtmdi/sms-hub/internal/adapters/sms/asanak	(cached)
ok  	github.com/mtmdi/sms-hub/internal/adapters/sms/mock	(cached)
ok  	github.com/mtmdi/sms-hub/internal/domain/botfilter	(cached)
ok  	github.com/mtmdi/sms-hub/internal/domain/filterast	(cached)
ok  	github.com/mtmdi/sms-hub/internal/domain/jalali	(cached)
ok  	github.com/mtmdi/sms-hub/internal/domain/nationalcode	(cached)
ok  	github.com/mtmdi/sms-hub/internal/domain/phone	(cached)
ok  	github.com/mtmdi/sms-hub/internal/domain/shortener	(cached)
ok  	github.com/mtmdi/sms-hub/internal/domain/smsparts	(cached)
ok  	github.com/mtmdi/sms-hub/internal/modules/auth	(cached)
ok  	github.com/mtmdi/sms-hub/internal/modules/otp	(cached)
ok  	github.com/mtmdi/sms-hub/internal/platform/broker	(cached)
ok  	github.com/mtmdi/sms-hub/internal/platform/cache	(cached)
ok  	github.com/mtmdi/sms-hub/internal/platform/config	(cached)
?   	github.com/mtmdi/sms-hub/internal/platform/db	[no test files]
?   	github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen	[no test files]
ok  	github.com/mtmdi/sms-hub/internal/platform/httpx	(cached)
ok  	github.com/mtmdi/sms-hub/internal/platform/logger	(cached)
?   	github.com/mtmdi/sms-hub/internal/ports	[no test files]
PASS: go vet, go build, and go test -race
==> Phase 1B static & available toolchain verification COMPLETE., ok  	github.com/mtmdi/sms-hub/internal/domain/botfilter	(cached)	coverage: 100.0% of statements
ok  	github.com/mtmdi/sms-hub/internal/domain/filterast	(cached)	coverage: 92.9% of statements
ok  	github.com/mtmdi/sms-hub/internal/domain/jalali	(cached)	coverage: 98.9% of statements
ok  	github.com/mtmdi/sms-hub/internal/domain/nationalcode	(cached)	coverage: 100.0% of statements
ok  	github.com/mtmdi/sms-hub/internal/domain/phone	(cached)	coverage: 95.3% of statements
ok  	github.com/mtmdi/sms-hub/internal/domain/shortener	(cached)	coverage: 100.0% of statements
ok  	github.com/mtmdi/sms-hub/internal/domain/smsparts	(cached)	coverage: 100.0% of statements
Domain total coverage: 95.3%
fuzz: elapsed: 0s, gathering baseline coverage: 0/54 completed
fuzz: elapsed: 0s, gathering baseline coverage: 54/54 completed, now fuzzing with 11 workers
fuzz: elapsed: 3s, execs: 686207 (228733/sec), new interesting: 1 (total: 55)
fuzz: elapsed: 3s, execs: 686207 (0/sec), new interesting: 1 (total: 55)
PASS
ok  	github.com/mtmdi/sms-hub/internal/domain/phone	3.401s
fuzz: elapsed: 0s, gathering baseline coverage: 0/340 completed
fuzz: elapsed: 0s, gathering baseline coverage: 340/340 completed, now fuzzing with 11 workers
fuzz: elapsed: 3s, execs: 148433 (49477/sec), new interesting: 6 (total: 346)
fuzz: elapsed: 4s, execs: 148433 (0/sec), new interesting: 6 (total: 346)
PASS
ok  	github.com/mtmdi/sms-hub/internal/domain/filterast	4.369s and === RUN   TestSendPatternOTPServiceLinesAndPromoGuard
--- PASS: TestSendPatternOTPServiceLinesAndPromoGuard (0.00s)
=== RUN   TestSendTemplateEndpointAndBalanceAndMsgStatus
--- PASS: TestSendTemplateEndpointAndBalanceAndMsgStatus (0.00s)
=== RUN   TestAsanakErrorMappingAndTimeout
=== RUN   TestAsanakErrorMappingAndTimeout/invalid_credentials_string_status
=== RUN   TestAsanakErrorMappingAndTimeout/expired_password
=== RUN   TestAsanakErrorMappingAndTimeout/bad_validation
=== RUN   TestAsanakErrorMappingAndTimeout/cannot_send_link
=== RUN   TestAsanakErrorMappingAndTimeout/credit_insufficient
=== RUN   TestAsanakErrorMappingAndTimeout/reseller_credit_insufficient
=== RUN   TestAsanakErrorMappingAndTimeout/promo_quiet_hours
=== RUN   TestAsanakErrorMappingAndTimeout/source_inactive
=== RUN   TestAsanakErrorMappingAndTimeout/destination_invalid
=== RUN   TestAsanakErrorMappingAndTimeout/daily_limit
=== RUN   TestAsanakErrorMappingAndTimeout/rate_limit_429
=== RUN   TestAsanakErrorMappingAndTimeout/internal_500/1004_ambiguous
--- PASS: TestAsanakErrorMappingAndTimeout (0.14s)
    --- PASS: TestAsanakErrorMappingAndTimeout/invalid_credentials_string_status (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/expired_password (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/bad_validation (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/cannot_send_link (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/credit_insufficient (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/reseller_credit_insufficient (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/promo_quiet_hours (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/source_inactive (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/destination_invalid (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/daily_limit (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/rate_limit_429 (0.00s)
    --- PASS: TestAsanakErrorMappingAndTimeout/internal_500/1004_ambiguous (0.00s)
PASS
ok  	github.com/mtmdi/sms-hub/internal/adapters/sms/asanak	(cached)
=== RUN   TestMockAdapterOutcomesAndLocalIDLookup
--- PASS: TestMockAdapterOutcomesAndLocalIDLookup (0.02s)
PASS
ok  	github.com/mtmdi/sms-hub/internal/adapters/sms/mock	(cached)
=== RUN   TestBearerJWTAndRBACMiddleware
--- PASS: TestBearerJWTAndRBACMiddleware (0.00s)
=== RUN   TestAPIKeyGenerationHashAndAuthMiddleware
--- PASS: TestAPIKeyGenerationHashAndAuthMiddleware (0.00s)
PASS
ok  	github.com/mtmdi/sms-hub/internal/modules/auth	(cached)
=== RUN   TestAsanakTwoServiceLinesFailoverAndZeroPlaintext
--- PASS: TestAsanakTwoServiceLinesFailoverAndZeroPlaintext (0.00s)
=== RUN   TestSharedWalletInsufficientCreditSkipsVsCrossAccountFailover
--- PASS: TestSharedWalletInsufficientCreditSkipsVsCrossAccountFailover (0.00s)
=== RUN   TestLocalIDLookupBranchesAndHoldVsFailoverPolicy
--- PASS: TestLocalIDLookupBranchesAndHoldVsFailoverPolicy (0.00s)
=== RUN   TestCircuitBreakerAndPromotionalLineBlockAndWalletBalanceCheck
--- PASS: TestCircuitBreakerAndPromotionalLineBlockAndWalletBalanceCheck (0.00s)
=== RUN   TestHTTPEndToEndETagKeyRotationIdempotencyAndRateLimit
--- PASS: TestHTTPEndToEndETagKeyRotationIdempotencyAndRateLimit (0.00s)
PASS
ok  	github.com/mtmdi/sms-hub/internal/modules/otp	(cached)
=== RUN   TestMemoryOTPQueuePublishConsumeAndDLQ
--- PASS: TestMemoryOTPQueuePublishConsumeAndDLQ (0.00s)
PASS
ok  	github.com/mtmdi/sms-hub/internal/platform/broker	(cached)
=== RUN   TestSealAndUnsealTokensZeroPlaintextLeak
--- PASS: TestSealAndUnsealTokensZeroPlaintextLeak (0.00s)
=== RUN   TestMemoryOTPStoreIdempotencyCooldownCapsAndRPS
--- PASS: TestMemoryOTPStoreIdempotencyCooldownCapsAndRPS (0.00s)
PASS
ok  	github.com/mtmdi/sms-hub/internal/platform/cache	(cached)
=== RUN   TestLoadRejectsProdDSNInDevelopment
--- PASS: TestLoadRejectsProdDSNInDevelopment (0.00s)
=== RUN   TestLoadRedirectorRejectsAppDBURL
--- PASS: TestLoadRedirectorRejectsAppDBURL (0.00s)
=== RUN   TestLoadDefaults
--- PASS: TestLoadDefaults (0.00s)
=== RUN   TestBoundedOTPLookupCap
--- PASS: TestBoundedOTPLookupCap (0.00s)
PASS
ok  	github.com/mtmdi/sms-hub/internal/platform/config	(cached)
?   	github.com/mtmdi/sms-hub/internal/platform/db	[no test files]
?   	github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen	[no test files]
=== RUN   TestStrongETagAndRequireIfMatch
--- PASS: TestStrongETagAndRequireIfMatch (0.00s)
=== RUN   TestWriteProblemFormatsRFC7807
--- PASS: TestWriteProblemFormatsRFC7807 (0.00s)
PASS
ok  	github.com/mtmdi/sms-hub/internal/platform/httpx	(cached)
=== RUN   TestLoggerRedactsPIIAndSecrets
--- PASS: TestLoggerRedactsPIIAndSecrets (0.00s)
PASS
ok  	github.com/mtmdi/sms-hub/internal/platform/logger	(cached) passed. Domain coverage was 95.3%, with both fuzz tests passing.
- **Key Decisions & Locked State** Broker definitions are copied before broker metadata is removed. The regression test runs with synthetic credentials in a temporary directory.
- **Next Active Step & Open Blockers** Submit the PR for Supervisor review and verify GitHub Actions. Live SMS-hub CP-01 checks remain separate.
