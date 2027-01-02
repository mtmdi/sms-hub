DOCKER ?= docker
COMPOSE = $(DOCKER) compose
PSQL ?= psql
PYTHON ?= python3
RUBY ?= ruby
GO ?= go
SQLC ?= sqlc
NPM ?= npm
RUNTIME = rabbitmq rabbitmq-otp redis-otp redis-edge minio

.PHONY: infra-up infra-down check-dev-db-guard migrate-up migrate-down seed verify-phase1a \
	openapi-validate sqlc-generate build-go test-go test-domain test-otp test-businesses test-crm test-campaigns test-ac-cmp-016 test-analytics test-ocr test-web build-web verify-phase1b

infra-up:
	@test -f .env && ! grep -q 'CHANGE_ME_DEV_ONLY' .env || { \
		printf '%s\n' 'Set unique values in .env using .env.example before startup.' >&2; exit 1; }
	$(COMPOSE) build minio
	$(COMPOSE) up -d --wait $(RUNTIME)
	$(COMPOSE) up -d dmz-network-init sms-egress-network-init
	$(COMPOSE) run --rm --no-deps minio-init

infra-down:
	$(COMPOSE) down

check-dev-db-guard:
	@set -eu; \
	if [ -z "$${SMSHUB_DB_MIGRATOR_URL:-}" ] && [ -f .env ]; then env_exports=$$(PYTHON=\"$(PYTHON)\" ./scripts/verify-phase1a.sh --export-env .env) || exit 1; eval "$$env_exports"; fi; \
	"$(PYTHON)" -c 'import os; from urllib.parse import urlparse; \
	bad = [n for n, v in (("SMSHUB_ENV", os.environ.get("SMSHUB_ENV", "")), ("PGDATABASE", os.environ.get("PGDATABASE", "")), ("SMSHUB_DB_MIGRATOR_URL", os.environ.get("SMSHUB_DB_MIGRATOR_URL", "")), ("SMSHUB_DB_APP_URL", os.environ.get("SMSHUB_DB_APP_URL", "")), ("SMSHUB_DB_EDGE_RO_URL", os.environ.get("SMSHUB_DB_EDGE_RO_URL", ""))) if "smshub_prod" in v.lower()]; \
	bad and (_ for _ in ()).throw(SystemExit(f"GUARD FAIL: {bad[0]} references forbidden smshub_prod target")); \
	env = os.environ.get("SMSHUB_ENV", ""); \
	env.lower() in ("prod", "production") and (_ for _ in ()).throw(SystemExit(f"GUARD FAIL: SMSHUB_ENV={env} is forbidden")); \
	pgdb = os.environ.get("PGDATABASE", ""); \
	pgdb != "smshub_dev" and (_ for _ in ()).throw(SystemExit(f"GUARD FAIL: PGDATABASE must be literally smshub_dev, got {pgdb!r}")); \
	murl = os.environ.get("SMSHUB_DB_MIGRATOR_URL", ""); \
	not murl and (_ for _ in ()).throw(SystemExit("GUARD FAIL: SMSHUB_DB_MIGRATOR_URL is required")); \
	bad_dsn = [(n, urlparse(d).path.lstrip("/")) for n, d in (("SMSHUB_DB_MIGRATOR_URL", murl), ("SMSHUB_DB_APP_URL", os.environ.get("SMSHUB_DB_APP_URL", "")), ("SMSHUB_DB_EDGE_RO_URL", os.environ.get("SMSHUB_DB_EDGE_RO_URL", ""))) if d and urlparse(d).path.lstrip("/") != "smshub_dev"]; \
	bad_dsn and (_ for _ in ()).throw(SystemExit(f"GUARD FAIL: {bad_dsn[0][0]} database must be literally smshub_dev, got {bad_dsn[0][1]!r}")); \
	print("PASS dev-db-guard: target strictly verified as smshub_dev")'

migrate-up: check-dev-db-guard
	@set -eu; \
	if [ -z "$${SMSHUB_DB_MIGRATOR_URL:-}" ] && [ -f .env ]; then env_exports=$$(PYTHON=\"$(PYTHON)\" ./scripts/verify-phase1a.sh --export-env .env) || exit 1; eval "$$env_exports"; fi; \
	edge_ro="$${SMSHUB_DB_EDGE_RO_USER:-smshub_dev_edge_ro}"; \
	app_role="$${SMSHUB_DB_APP_USER:-smshub_dev_app}"; \
	for migration in $$(LC_ALL=C printf "%s\n" db/migrations/*.up.sql | LC_ALL=C sort); do \
		"$(PSQL)" -X -v ON_ERROR_STOP=1 -1 "$$SMSHUB_DB_MIGRATOR_URL" -f "$$migration"; \
	done; \
	for grant in db/grants/*.sql; do \
		"$(PSQL)" -X -v ON_ERROR_STOP=1 -1 \
			-v edge_ro_role="$$edge_ro" \
			-v app_role="$$app_role" \
			"$$SMSHUB_DB_MIGRATOR_URL" -f "$$grant"; \
	done

migrate-down: check-dev-db-guard
	@set -eu; \
	if [ -z "$${SMSHUB_DB_MIGRATOR_URL:-}" ] && [ -f .env ]; then env_exports=$$(PYTHON=\"$(PYTHON)\" ./scripts/verify-phase1a.sh --export-env .env) || exit 1; eval "$$env_exports"; fi; \
	for migration in $$(LC_ALL=C printf "%s\n" db/migrations/*.down.sql | LC_ALL=C sort -r); do \
		"$(PSQL)" -X -v ON_ERROR_STOP=1 -1 "$$SMSHUB_DB_MIGRATOR_URL" -f "$$migration"; \
	done

seed: check-dev-db-guard
	@set -eu; \
	if [ -z "$${SMSHUB_DB_MIGRATOR_URL:-}" ] && [ -f .env ]; then env_exports=$$(PYTHON=\"$(PYTHON)\" ./scripts/verify-phase1a.sh --export-env .env) || exit 1; eval "$$env_exports"; fi; \
	app_role="$${SMSHUB_DB_APP_USER:-smshub_dev_app}"; \
	for seed in db/seeds/*.sql; do \
		"$(PSQL)" -X -v ON_ERROR_STOP=1 -1 \
			-v app_role="$$app_role" \
			"$$SMSHUB_DB_MIGRATOR_URL" -f "$$seed"; \
	done

verify-phase1a:
	DOCKER="$(DOCKER)" PSQL="$(PSQL)" PYTHON="$(PYTHON)" ./scripts/verify-phase1a.sh

openapi-validate:
	@"$(RUBY)" -EUTF-8 -ryaml -e 'YAML.safe_load(File.read("contracts/openapi.yaml", encoding: "UTF-8")); YAML.safe_load(File.read("contracts/asyncapi-queues.yaml", encoding: "UTF-8")); puts "PASS: contracts/openapi.yaml and contracts/asyncapi-queues.yaml valid YAML"'

sqlc-generate:
	@command -v "$(SQLC)" >/dev/null 2>&1 || { printf '%s\n' 'sqlc is not installed on this host.' >&2; exit 1; }
	"$(SQLC)" generate -f sqlc.yaml

build-go:
	@command -v "$(GO)" >/dev/null 2>&1 || { printf '%s\n' 'go is not installed on this host.' >&2; exit 1; }
	"$(GO)" vet ./...
	"$(GO)" build ./...

test-go:
	@command -v "$(GO)" >/dev/null 2>&1 || { printf '%s\n' 'go is not installed on this host.' >&2; exit 1; }
	"$(GO)" test -race ./...

test-domain:
	@set -eu; export PATH="/opt/homebrew/bin:/usr/local/bin:$$PATH"; \
	command -v "$(GO)" >/dev/null 2>&1 || { printf '%s\n' 'go is not installed on this host.' >&2; exit 1; }; \
	trap 'rm -f /tmp/smshub-domain-cover.out' EXIT; \
	"$(GO)" test -race -coverprofile=/tmp/smshub-domain-cover.out ./internal/domain/...; \
	total=$$("$(GO)" tool cover -func=/tmp/smshub-domain-cover.out | awk '/^total:/ {gsub(/%/, "", $$NF); print $$NF}'); \
	printf 'Domain total coverage: %s%%\n' "$$total"; \
	"$(PYTHON)" -c "import sys; sys.exit(0 if float(sys.argv[1]) >= 95.0 else 1)" "$$total" || { \
		printf 'FAIL: domain coverage %s%% is below 95.0%%\n' "$$total" >&2; exit 1; }; \
	"$(GO)" test -run='^$$' -fuzz=FuzzNormalizePhone -fuzztime=3s ./internal/domain/phone; \
	"$(GO)" test -run='^$$' -fuzz=FuzzCompileFilterAST -fuzztime=3s ./internal/domain/filterast

test-businesses:
	"$(GO)" test -race -count=1 ./internal/modules/businesses/...
	@if test -n "$${SMSHUB_DISPOSABLE_PG_URL:-}"; then "$(GO)" test -race -count=1 -run TestBusinessConsent ./internal/modules/crm/...; fi

test-crm:
	"$(GO)" test -race -count=1 ./internal/modules/crm/...

test-analytics:
	@deps=$$("$(GO)" list -f '{{join .Deps "\n"}}' ./cmd/redirector) || exit 1; \
	if printf '%s\n' "$$deps" | grep -E '/internal/modules/(crm|otp|campaigns|auth|analytics)(/|$$)'; then echo "Forbidden edge dependency"; exit 1; fi
	"$(GO)" test -race -count=1 ./internal/modules/redirector/... ./internal/modules/analytics/... ./internal/adapters/analytics/... ./internal/platform/cache/...

test-campaigns:
	@export PATH="/opt/homebrew/bin:/usr/local/bin:$$PATH"; \
	command -v "$(GO)" >/dev/null 2>&1 || { printf '%s\n' 'go is not installed on this host.' >&2; exit 1; }; \
	"$(GO)" test -race -count=1 -v ./internal/modules/campaigns/...

# Phase 5A AC-CMP-016 Concurrency Gate (Disposable Postgres + Mock Provider, Zero Real SMS, Separate from SPEC-06 CP-03)
test-ac-cmp-016:
	@set -eu; export PATH="/opt/homebrew/bin:/usr/local/bin:$$PATH"; \
	command -v "$(GO)" >/dev/null 2>&1 || { printf '%s\n' 'go is not installed on this host.' >&2; exit 1; }; \
	test -n "$${SMSHUB_DISPOSABLE_PG_URL:-$${AC_CMP_016_PG_URL:-}}" || { \
		printf '%s\n' 'FAIL: SMSHUB_DISPOSABLE_PG_URL is required for Phase 5A AC-CMP-016 acceptance gate (refusing to skip).' >&2; exit 1; }; \
	AC_CMP_016_REQUIRED=1 "$(GO)" test -race -count=1 -v -run TestACCMP016 ./internal/modules/campaigns/...

test-otp:
	@export PATH="/opt/homebrew/bin:/usr/local/bin:$$PATH"; \
	command -v "$(GO)" >/dev/null 2>&1 || { printf '%s\n' 'go is not installed on this host.' >&2; exit 1; }; \
	"$(GO)" test -race -count=1 -v ./internal/adapters/sms/... ./internal/modules/auth/... ./internal/modules/otp/... ./internal/platform/...

test-ocr:
	@deps=$$("$(GO)" list -f '{{join .Deps "\n"}}' ./cmd/redirector) || exit 1; if printf '%s\n' "$$deps" | grep -E '/internal/modules/(ocr|crm|otp|campaigns|auth|analytics)(/|$$)'; then exit 1; fi
	"$(GO)" test -race -count=1 -v ./internal/modules/ocr/... ./internal/platform/storage/...
	"$(PYTHON)" -m pytest -q services/ocr-worker/tests

test-web:
	"$(NPM)" --prefix web run test

build-web:
	@export PATH="/opt/homebrew/bin:/usr/local/bin:$$PATH"; \
	"$(NPM)" --prefix web run typecheck && "$(NPM)" --prefix web run build

verify-phase1b:
	DOCKER="$(DOCKER)" PYTHON="$(PYTHON)" RUBY="$(RUBY)" NPM="$(NPM)" GO="$(GO)" SQLC="$(SQLC)" ./scripts/verify-phase1b.sh

.PHONY: test-e2e-web test-e2e-live
test-e2e-web: build-web
	cd web && "$(NPM)" exec --offline -- tsc --noEmit --module esnext --moduleResolution bundler --target es2022 --skipLibCheck --strict playwright.config.ts e2e/*.ts
	PLAYWRIGHT_LIVE=0 "$(NPM)" --prefix web run test:e2e

test-e2e-live:
	@test -n "$(PLAYWRIGHT_BASE_URL)" || { echo "Set PLAYWRIGHT_BASE_URL to the approved Phase 8 origin"; exit 1; }
	PLAYWRIGHT_LIVE=1 PLAYWRIGHT_BASE_URL="$(PLAYWRIGHT_BASE_URL)" "$(NPM)" --prefix web run test:e2e

.PHONY: prod-env-example verify-prod
prod-env-example:
	@sed -n 's/^# env //p' docker-compose.prod.yml

verify-prod:
	DOCKER="$(DOCKER)" PYTHON="$(PYTHON)" ./scripts/verify-phase1a.sh --prod-only
