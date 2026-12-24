#!/bin/sh
set -eu
: "${DATABASE_URL:?DATABASE_URL is required}"
SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
MIGRATIONS_DIR="${MIGRATIONS_DIR:-$SCRIPT_DIR/../../services/api/migrations}"
if [ ! -d "$MIGRATIONS_DIR" ]; then echo "Migration directory not found: $MIGRATIONS_DIR" >&2; exit 1; fi
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -q <<'SQL'
CREATE TABLE IF NOT EXISTS momken_schema_migrations (
  version TEXT PRIMARY KEY,
  applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
SQL
legacy_complete="$(psql "$DATABASE_URL" -X -A -t -v ON_ERROR_STOP=1 -c "
SELECT CASE WHEN
  to_regclass('public.users') IS NOT NULL
  AND to_regclass('public.hosts') IS NOT NULL
  AND to_regclass('public.ssh_keys') IS NOT NULL
  AND to_regclass('public.oauth_refresh_tokens') IS NOT NULL
  AND to_regclass('public.agent_enrollments') IS NOT NULL
  AND to_regclass('public.agent_commands') IS NOT NULL
  AND to_regclass('public.agent_terminal_io') IS NOT NULL
  AND to_regclass('public.host_monitoring_samples') IS NOT NULL
  AND to_regclass('public.remote_jobs') IS NOT NULL
  AND to_regclass('public.resource_alert_events') IS NOT NULL
  AND to_regclass('public.ephemeral_download_links') IS NOT NULL
  AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='hosts' AND column_name='connection_type')
  AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='agent_commands' AND column_name='task_kind')
  THEN 'yes' ELSE 'no' END
")"
applied_count="$(psql "$DATABASE_URL" -X -A -t -v ON_ERROR_STOP=1 -c 'SELECT count(*) FROM momken_schema_migrations')"
if [ "$legacy_complete" = "yes" ] && [ "$applied_count" = "0" ]; then
  # The legacy schema predates the migration ledger and already contains the
  # schema through 031. Do not baseline newer files: they must still execute.
  LEGACY_BASELINE_VERSION=31
  echo "Existing complete schema detected; recording legacy baseline through 031."
  for migration in "$MIGRATIONS_DIR"/*.sql; do
    [ -f "$migration" ] || continue
    version="$(basename "$migration")"
    number="${version%%_*}"
    case "$number" in
      ''|*[!0-9]*) continue ;;
    esac
    if [ "$number" -le "$LEGACY_BASELINE_VERSION" ]; then
      psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -q -c "INSERT INTO momken_schema_migrations(version) VALUES ('$version') ON CONFLICT DO NOTHING"
    fi
  done
fi
for migration in "$MIGRATIONS_DIR"/*.sql; do
  [ -f "$migration" ] || continue
  version="$(basename "$migration")"
  applied="$(psql "$DATABASE_URL" -X -A -t -v ON_ERROR_STOP=1 -c "SELECT 1 FROM momken_schema_migrations WHERE version = '$version'")"
  if [ "$applied" = "1" ]; then continue; fi
  echo "Applying $version"
  psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction --file "$migration"
  psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -q -c "INSERT INTO momken_schema_migrations(version) VALUES ('$version')"
done
echo "Database schema is up to date."
exec "$@"
