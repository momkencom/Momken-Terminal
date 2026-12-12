#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
ENV_FILE="${ENV_FILE:-$ROOT_DIR/.env.coolify}"
COMPOSE_FILE="$ROOT_DIR/deploy/coolify/compose.yaml"
KNOWN_HOSTS_FILE="${KNOWN_HOSTS_FILE:-/etc/momken-terminal/ssh/known_hosts}"

fail() { printf 'PRE-FLIGHT FAILED: %s\n' "$*" >&2; exit 1; }
pass() { printf 'OK: %s\n' "$*"; }

[[ -f "$ENV_FILE" ]] || fail "Missing $ENV_FILE. Run deploy/coolify/generate-env.sh first."
[[ -r "$ENV_FILE" ]] || fail "Environment file is not readable."
command -v docker >/dev/null 2>&1 || fail "Docker CLI is not installed."
docker info >/dev/null 2>&1 || fail "Docker Engine is unavailable."
docker compose version >/dev/null 2>&1 || fail "Docker Compose plugin is unavailable."
pass "Docker Engine and Compose are available."

for key in POSTGRES_USER POSTGRES_PASSWORD POSTGRES_DB CREDENTIAL_ENCRYPTION_KEY MCP_ADMIN_KEY LOCAL_ADMIN_PASSWORD; do
  grep -Eq "^${key}=.+" "$ENV_FILE" || fail "Missing $key in environment file."
done
grep -Eq '^CREDENTIAL_ENCRYPTION_KEY=[0-9a-fA-F]{64}$' "$ENV_FILE" || fail "CREDENTIAL_ENCRYPTION_KEY must be exactly 64 hexadecimal characters."
grep -Eq '^MCP_ADMIN_KEY=[0-9a-fA-F]{64}$' "$ENV_FILE" || fail "MCP_ADMIN_KEY must be exactly 64 hexadecimal characters."
grep -Eq '^POSTGRES_PASSWORD=[0-9a-fA-F]{64}$' "$ENV_FILE" || fail "POSTGRES_PASSWORD must be exactly 64 hexadecimal characters."
grep -Eq '^LOCAL_ADMIN_PASSWORD=[0-9a-fA-F]{64}$' "$ENV_FILE" || fail "LOCAL_ADMIN_PASSWORD must be exactly 64 hexadecimal characters."
grep -Fxq 'MCP_PUBLIC_ORIGIN=https://terminal.momken.com' "$ENV_FILE" || fail "MCP_PUBLIC_ORIGIN must equal https://terminal.momken.com."
pass "Required variables and secret formats are valid (values not displayed)."

for volume in momken-terminal-production-pgdata momken-terminal-production-preview-artifacts momken-terminal-production-ephemeral-downloads; do
  docker volume inspect "$volume" >/dev/null 2>&1 || fail "Required external Docker volume is missing: $volume"
done
pass "All required external Docker volumes exist."

[[ -s "$KNOWN_HOSTS_FILE" ]] || fail "SSH known_hosts is missing or empty: $KNOWN_HOSTS_FILE"
[[ -r "$KNOWN_HOSTS_FILE" ]] || fail "SSH known_hosts is not readable: $KNOWN_HOSTS_FILE"
pass "SSH known_hosts exists and is readable."

docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" config -q || fail "Docker Compose configuration validation failed."
pass "Coolify Compose configuration is valid."
printf '\nPre-flight passed. No containers were started, stopped, or modified.\n'
