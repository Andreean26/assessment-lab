# AssessmentLab — root tasks.
#
# Assumed layout (owned by other workers):
#   app/backend   Go modular monolith, entrypoint ./cmd/api, sub-commands `migrate` and `seed`
#   app/frontend  Vite + React SPA
#   app/runner    Go code runner (Phase 3)
#   app/deploy    docker-compose, database bootstrap, Kubernetes manifests
#
# Nothing here hardcodes an environment: the targets that talk to the database
# or start the API load the root `.env` (copy `.env.example`) and export it to
# the child process. `make migrate` uses CAP_MIGRATION_DATABASE_URL (owner role);
# runtime uses CAP_DATABASE_URL (app role).

SHELL := /bin/bash
# Compose interpolation (`${VAR}` in docker-compose.yml) reads this file when it
# exists, so `cp .env.example .env` is enough for the compose path too.
COMPOSE_ENV := $(if $(wildcard .env), --env-file .env,)
COMPOSE := docker compose$(COMPOSE_ENV) -f app/deploy/docker-compose.yml
K8S_DIR := app/deploy/k8s

# Source the root .env when it exists, exporting every value to the child.
# `set -a` makes the assignments from `. ./.env` exported automatically.
ENV_LOAD = set -a; [ -f .env ] && . ./.env; set +a;

# `make dev` / `make dev-api` serve the SPA from Vite on :5173, so the browser
# Origin is :5173 and Google must redirect back there. These overrides apply to
# those two targets ONLY. docker-compose and the Kubernetes ConfigMap keep the
# real origin from .env / ConfigMap and never inherit them.
VITE_ORIGIN_ENV = export CAP_APP_PUBLIC_ORIGIN=http://localhost:5173 \
                         CAP_GOOGLE_REDIRECT_URL=http://localhost:5173/api/v1/auth/google/callback \
                         CAP_PORTAL_GOOGLE_REDIRECT_URL=http://localhost:5173/api/v1/portal/auth/google/callback;

.PHONY: help dev dev-api dev-web build test lint migrate seed \
        docker-up docker-down docker-logs compose-config k8s-validate

help:
	@echo "AssessmentLab"
	@echo "  make dev            run API (:8080) + Vite dev server together"
	@echo "  make dev-api        run only the Go API"
	@echo "  make dev-web        run only the Vite dev server"
	@echo "  make build          build backend + frontend"
	@echo "  make test           go test ./... + frontend tests when present"
	@echo "  make lint           go vet ./... + frontend lint when present"
	@echo "  make migrate        apply database migrations (owner DSN)"
	@echo "  make seed           insert local seed data (sub-command `seed`)"
	@echo "  make docker-up      local stack: postgres, s3, mailpit, oidc, caddy, api, web"
	@echo "  make docker-down    stop the local stack (keeps volumes)"
	@echo "  make compose-config validate docker-compose.yml"
	@echo "  make k8s-validate   render kustomization + parse every manifest"

dev:
	@$(ENV_LOAD) \
	$(VITE_ORIGIN_ENV) \
	trap 'kill 0' INT TERM; \
	( cd app/backend && go run ./cmd/api ) & \
	( cd app/frontend && npm run dev ) & \
	wait

dev-api:
	@$(ENV_LOAD) $(VITE_ORIGIN_ENV) cd app/backend && go run ./cmd/api

dev-web:
	cd app/frontend && npm run dev

build:
	cd app/backend && go build ./...
	cd app/frontend && npm run build

test:
	cd app/backend && go test ./...
	cd app/frontend && npm run test --if-present

lint:
	cd app/backend && go vet ./...
	cd app/frontend && npm run lint --if-present

migrate:
	@$(ENV_LOAD) cd app/backend && go run ./cmd/api migrate

seed:
	@$(ENV_LOAD) cd app/backend && go run ./cmd/api seed

docker-up:
	$(COMPOSE) up --build -d
	@echo "API behind Caddy: http://localhost:8080"
	@echo "Mailpit:          http://localhost:8025"
	@echo "SeaweedFS S3:     http://localhost:8333"
	@echo "Mock OIDC:        http://localhost:9090/default"
	@echo "Run migrations:   $(COMPOSE) run --rm api migrate"

docker-down:
	$(COMPOSE) down

docker-logs:
	$(COMPOSE) logs -f api web caddy

compose-config:
	$(COMPOSE) config -q
	@echo "compose config OK"

k8s-validate:
	kubectl kustomize $(K8S_DIR) > /dev/null
	@for f in $(K8S_DIR)/*.yaml; do \
		python3 -c "import sys, yaml; list(yaml.safe_load_all(open(sys.argv[1])))" "$$f" || exit 1; \
	done
	@echo "kustomize build + YAML parse OK"
