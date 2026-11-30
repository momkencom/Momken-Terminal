#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
COMPOSE=(docker compose --env-file .env.production -f deploy/production/compose.yaml)
test -f .env.production || { echo ".env.production is missing" >&2; exit 1; }
"${COMPOSE[@]}" config -q
if "${COMPOSE[@]}" ps --status running -q db | grep -q .; then
  ./deploy/scripts/backup-production-db.sh
fi
momken-build -- "${COMPOSE[@]}" up -d --build
for attempt in $(seq 1 90); do
  api_status="$(docker inspect --format '{{.State.Health.Status}}' momken-terminal-production-api 2>/dev/null || true)"
  web_status="$(docker inspect --format '{{.State.Health.Status}}' momken-terminal-production-web 2>/dev/null || true)"
  if [ "$api_status" = "healthy" ] && [ "$web_status" = "healthy" ]; then break; fi
  if [ "$attempt" -eq 90 ]; then
    "${COMPOSE[@]}" ps
    "${COMPOSE[@]}" logs --tail=120 api web
    exit 1
  fi
  sleep 2
done
auth_status="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 http://127.0.0.1:3001/api/v1/auth/me)"
if [ "$auth_status" != "401" ] && [ "$auth_status" != "200" ]; then
  echo "Production API proxy check failed: HTTP $auth_status" >&2
  exit 1
fi
for attempt in $(seq 1 15); do
  if curl --fail --silent https://terminal.momken.com/ >/dev/null; then
    echo "Production deployment healthy: https://terminal.momken.com"
    exit 0
  fi
  sleep 2
done
echo "Production containers are healthy, but the public domain did not respond." >&2
exit 1
