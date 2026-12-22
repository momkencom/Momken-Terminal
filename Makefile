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

setup: ## Create or safely complete a development or production environment file (ENV=development|production)
	@set -Eeuo pipefail; \
	mode="$(ENV)"; \
	case "$$mode" in development) template="$(ROOT_DIR)/.env.example"; target="$(ROOT_DIR)/.env"; db_host="127.0.0.1:5433";; production) template="$(ROOT_DIR)/.env.production.example"; target="$(ROOT_DIR)/.env.production"; db_host="db:5432";; *) echo "Usage: make setup ENV=development|production" >&2; exit 2;; esac; \
	test -f "$$template" || { echo "Missing environment template: $$template" >&2; exit 1; }; \
	command -v openssl >/dev/null || { echo "OpenSSL is required to generate secrets." >&2; exit 1; }; \
	if [[ ! -e "$$target" ]]; then cp "$$template" "$$target"; echo "Created $$target from template."; else echo "Updating missing or invalid secrets in existing $$target; other settings are preserved."; fi; \
	set_value() { key="$$1"; value="$$2"; if grep -q "^$${key}=" "$$target"; then sed -i "s|^$${key}=.*|$${key}=$${value}|" "$$target"; else printf '%s=%s\n' "$$key" "$$value" >> "$$target"; fi; }; \
	get_value() { sed -n "s/^$${1}=//p" "$$target" | head -n1; }; \
	pg_user="$$(get_value POSTGRES_USER)"; pg_db="$$(get_value POSTGRES_DB)"; \
	[[ -n "$$pg_user" ]] || { pg_user=momken_terminal; set_value POSTGRES_USER "$$pg_user"; }; [[ -n "$$pg_db" ]] || { pg_db=momken_terminal; set_value POSTGRES_DB "$$pg_db"; }; \
	pg_password="$$(get_value POSTGRES_PASSWORD)"; if [[ "$${#pg_password}" -lt 20 || "$$pg_password" == replace-* ]]; then pg_password="$$(openssl rand -hex 32)"; set_value POSTGRES_PASSWORD "$$pg_password"; fi; \
	for key in CREDENTIAL_ENCRYPTION_KEY MCP_ADMIN_KEY; do value="$$(get_value "$$key")"; if [[ ! "$$value" =~ ^[0-9a-fA-F]{64}$$ ]]; then set_value "$$key" "$$(openssl rand -hex 32)"; fi; done; \
	admin_password="$$(get_value LOCAL_ADMIN_PASSWORD)"; if [[ "$${#admin_password}" -lt 16 || "$$admin_password" == replace-* ]]; then set_value LOCAL_ADMIN_PASSWORD "$$(openssl rand -hex 32)"; fi; \
	set_value DATABASE_URL "postgres://$${pg_user}:$${pg_password}@$${db_host}/$${pg_db}?sslmode=disable"; \
	chmod 600 "$$target"; \
	echo "Environment ready: $$target (permissions 0600)."; echo "Review MCP_PUBLIC_ORIGIN, LOCAL_USER_EMAIL and SSH_KNOWN_HOSTS before starting services."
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
	@grep -Eq '^LOCAL_ADMIN_PASSWORD=.{16,}$' "$(ENV_FILE)" || { echo "LOCAL_ADMIN_PASSWORD must contain at least 16 characters." >&2; exit 1; }
	@grep -Fxq 'MCP_PUBLIC_ORIGIN=$(PUBLIC_URL)' "$(ENV_FILE)" || { echo "MCP_PUBLIC_ORIGIN must exactly match PUBLIC_URL ($(PUBLIC_URL)); override PUBLIC_URL for a different production domain." >&2; exit 1; }
	@grep -Eq '^LOCAL_USER_EMAIL=[^[:space:]@]+@[^[:space:]@]+$' "$(ENV_FILE)" || { echo "LOCAL_USER_EMAIL must be a valid non-empty email address." >&2; exit 1; }
	@test -f /etc/momken-terminal/ssh/known_hosts && test -r /etc/momken-terminal/ssh/known_hosts || { echo "Create /etc/momken-terminal/ssh/known_hosts and make it readable before deployment." >&2; exit 1; }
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
		$(ROOT_DIR)/deploy/scripts/backup-production-db.sh; \
	else \
		echo "No running production database detected; skipping pre-deploy backup."; \
	fi
	@$(COMPOSE) build --pull
	@$(COMPOSE) up -d --remove-orphans
	@$(MAKE) --no-print-directory health HEALTH_TIMEOUT=$(HEALTH_TIMEOUT) POLL_INTERVAL=$(POLL_INTERVAL)
	@$(MAKE) --no-print-directory smoke PUBLIC_URL="$(PUBLIC_URL)"
	@echo "Production deployment completed successfully: $(PUBLIC_URL)"
