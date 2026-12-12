.DEFAULT_GOAL := help
SHELL := /usr/bin/env bash
.SHELLFLAGS := -Eeuo pipefail -c

ENV ?= production

ROOT_DIR := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))
ENV_FILE ?= $(ROOT_DIR)/.env.production
COMPOSE_FILE ?= $(ROOT_DIR)/deploy/production/compose.yaml
COMPOSE := docker compose --env-file $(ENV_FILE) -f $(COMPOSE_FILE)
PUBLIC_URL ?= https://terminal.momken.com
HEALTH_TIMEOUT ?= 180
POLL_INTERVAL ?= 2

.PHONY: help setup check-docker check-env config build up start stop restart down status ps logs logs-api logs-web logs-db backup deploy health smoke

help: ## Show available production commands
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_.-]+:.*## / {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

setup: ## Generate a private development or production environment file (ENV=development|production)
	@set -Eeuo pipefail; \
	mode="$(ENV)"; \
	case "$mode" in development) template="$(ROOT_DIR)/.env.example"; target="$(ROOT_DIR)/.env"; db_host="127.0.0.1:5433"; origin="http://127.0.0.1:3000";; \
	production) template="$(ROOT_DIR)/.env.production.example"; target="$(ROOT_DIR)/.env.production"; db_host="db:5432"; origin="https://terminal.momken.com";; \
	*) echo "Usage: make setup ENV=development|production" >&2; exit 2;; esac; \
	test -f "$template" || { echo "Missing environment template: $template" >&2; exit 1; }; \
	if [[ -e "$target" ]]; then echo "Refusing to overwrite existing $target; back it up or edit it manually." >&2; exit 1; fi; \
	command -v openssl >/dev/null || { echo "OpenSSL is required to generate secrets." >&2; exit 1; }; \
	cp "$template" "$target"; \
	set_value() { key="$1"; value="$2"; if grep -q "^${key}=" "$target"; then sed -i "s|^${key}=.*|${key}=${value}|" "$target"; else printf '%s=%s\n' "$key" "$value" >> "$target"; fi; }; \
	pg_user="$(sed -n 's/^POSTGRES_USER=//p' "$target" | head -n1)"; pg_db="$(sed -n 's/^POSTGRES_DB=//p' "$target" | head -n1)"; \
	pg_password="$(openssl rand -hex 32)"; \
	set_value POSTGRES_PASSWORD "$pg_password"; \
	set_value DATABASE_URL "postgres://${pg_user}:${pg_password}@${db_host}/${pg_db}?sslmode=disable"; \
	set_value CREDENTIAL_ENCRYPTION_KEY "$(openssl rand -hex 32)"; \
	set_value MCP_ADMIN_KEY "$(openssl rand -hex 32)"; \
	set_value LOCAL_ADMIN_PASSWORD "$(openssl rand -hex 32)"; \
	if [[ "$mode" == production ]]; then set_value MCP_PUBLIC_ORIGIN "$origin"; fi; \
	chmod 600 "$target"; \
	echo "Created $target with unique random secrets (mode 600)."; \
	echo "Review non-secret settings such as MCP_PUBLIC_ORIGIN, LOCAL_USER_EMAIL and SSH_KNOWN_HOSTS before starting services."

check-docker: ## Verify Docker Engine and Compose are available
	@command -v docker >/dev/null || { echo "Docker is required" >&2; exit 1; }
	@docker info >/dev/null
	@docker compose version >/dev/null

check-env: check-docker ## Validate production environment file and required secrets
	@test -f "$(ENV_FILE)" || { echo "Missing $(ENV_FILE). Copy .env.production.example and configure unique secrets." >&2; exit 1; }
	@chmod 600 "$(ENV_FILE)"
	@grep -Eq '^CREDENTIAL_ENCRYPTION_KEY=[0-9a-fA-F]{64}$$' "$(ENV_FILE)" || { echo "CREDENTIAL_ENCRYPTION_KEY must be exactly 64 hexadecimal characters." >&2; exit 1; }
	@grep -Eq '^MCP_ADMIN_KEY=[0-9a-fA-F]{64}$$' "$(ENV_FILE)" || { echo "MCP_ADMIN_KEY must be exactly 64 hexadecimal characters." >&2; exit 1; }
	@grep -Eq '^POSTGRES_PASSWORD=.{20,}$$' "$(ENV_FILE)" || { echo "POSTGRES_PASSWORD must contain at least 20 characters." >&2; exit 1; }
	@grep -Eq '^LOCAL_ADMIN_PASSWORD=.{16,}$$' "$(ENV_FILE)" || { echo "LOCAL_ADMIN_PASSWORD must contain at least 16 characters." >&2; exit 1; }
	@$(COMPOSE) config -q

config: check-env ## Validate the resolved production Compose configuration
	@echo "Production Compose configuration is valid."

build: check-env ## Build production API and web images
	@$(COMPOSE) build --pull

up: check-env ## Start production containers without rebuilding
	@$(COMPOSE) up -d --remove-orphans

start: up ## Alias for up

stop: check-docker ## Stop production containers without deleting data
	@$(COMPOSE) stop

restart: check-env ## Restart production containers
	@$(COMPOSE) restart

down: check-docker ## Remove production containers and network; preserve named volumes
	@$(COMPOSE) down

status: check-docker ## Show production container status
	@$(COMPOSE) ps

ps: status ## Alias for status

logs: check-docker ## Follow logs from all production services
	@$(COMPOSE) logs -f --tail=100

logs-api: check-docker ## Follow API logs
	@$(COMPOSE) logs -f --tail=100 api

logs-web: check-docker ## Follow web logs
	@$(COMPOSE) logs -f --tail=100 web

logs-db: check-docker ## Follow PostgreSQL logs
	@$(COMPOSE) logs -f --tail=100 db

backup: check-env ## Create a compressed PostgreSQL production backup
	@$(ROOT_DIR)/deploy/scripts/backup-production-db.sh

health: check-docker ## Wait until API and web containers report healthy
	@deadline=$$((SECONDS + $(HEALTH_TIMEOUT))); \
	while (( SECONDS < deadline )); do \
		api=$$(docker inspect --format '{{.State.Health.Status}}' momken-terminal-production-api 2>/dev/null || true); \
		web=$$(docker inspect --format '{{.State.Health.Status}}' momken-terminal-production-web 2>/dev/null || true); \
		if [[ "$$api" == healthy && "$$web" == healthy ]]; then \
			echo "API and web containers are healthy."; exit 0; \
		fi; \
		if [[ "$$api" == unhealthy || "$$web" == unhealthy ]]; then \
			$(COMPOSE) ps; $(COMPOSE) logs --tail=120 api web; exit 1; \
		fi; \
		sleep $(POLL_INTERVAL); \
	done; \
	echo "Timed out waiting for production health checks." >&2; \
	$(COMPOSE) ps; $(COMPOSE) logs --tail=120 api web; exit 1

smoke: check-docker ## Verify local reverse-proxy target and public HTTPS endpoint
	@code=$$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 http://127.0.0.1:3001/api/v1/auth/me); \
	case "$$code" in 200|401) echo "Local web/API proxy OK (HTTP $$code).";; *) echo "Local proxy check failed (HTTP $$code)." >&2; exit 1;; esac
	@curl --fail --silent --show-error --max-time 15 "$(PUBLIC_URL)/" >/dev/null
	@echo "Public endpoint OK: $(PUBLIC_URL)"

deploy: check-env ## Backup existing DB, build, deploy, wait for health, and smoke-test
	@if $(COMPOSE) ps --status running -q db | grep -q .; then \
		./deploy/scripts/backup-production-db.sh; \
	else \
		echo "No running production database detected; skipping pre-deploy backup."; \
	fi
	@$(COMPOSE) build --pull
	@$(COMPOSE) up -d --remove-orphans
	@$(MAKE) --no-print-directory health HEALTH_TIMEOUT=$(HEALTH_TIMEOUT) POLL_INTERVAL=$(POLL_INTERVAL)
	@$(MAKE) --no-print-directory smoke PUBLIC_URL="$(PUBLIC_URL)"
	@echo "Production deployment completed successfully: $(PUBLIC_URL)"
