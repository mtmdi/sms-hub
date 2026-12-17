DOCKER ?= docker
COMPOSE = $(DOCKER) compose
RUNTIME = postgres rabbitmq rabbitmq-otp redis-otp redis-edge minio matomo

.PHONY: infra-up infra-down migrate-up migrate-down seed verify-phase1a

infra-up:
	@test -f .env && ! grep -q 'CHANGE_ME_LOCAL_DEV_ONLY' .env || { \
		printf '%s\n' 'Set unique local values in .env using .env.example before startup.' >&2; exit 1; }
	$(COMPOSE) build minio
	$(COMPOSE) up -d --wait $(RUNTIME)
	$(COMPOSE) up -d dmz-network-init sms-egress-network-init
	$(COMPOSE) run --rm --no-deps minio-init

infra-down:
	$(COMPOSE) down

migrate-up:
	$(COMPOSE) exec -T postgres sh -ec 'for migration in /workspace/db/migrations/*.up.sql; do \
		psql -X -v ON_ERROR_STOP=1 -1 -U smshub_admin -d smshub -f "$$migration"; \
	done'

migrate-down:
	$(COMPOSE) exec -T postgres sh -ec 'for migration in $$(printf "%s\n" /workspace/db/migrations/*.down.sql | sort -r); do \
		psql -X -v ON_ERROR_STOP=1 -1 -U smshub_admin -d smshub -f "$$migration"; \
	done'

seed:
	$(COMPOSE) exec -T postgres sh -ec 'for seed in /workspace/db/seeds/*.sql; do \
		psql -X -v ON_ERROR_STOP=1 -1 -U smshub_admin -d smshub -f "$$seed"; \
	done'

verify-phase1a:
	DOCKER="$(DOCKER)" ./scripts/verify-phase1a.sh
