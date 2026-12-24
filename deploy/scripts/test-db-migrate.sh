#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/migrations"
: > "$tmp/ledger"
: > "$tmp/applied"

cat > "$tmp/bin/psql" <<'PSQL'
#!/usr/bin/env bash
set -euo pipefail
args="$*"
if [[ "$args" == *"--file"* ]]; then
  file=""
  previous=""
  for arg in "$@"; do
    if [[ "$previous" == "--file" ]]; then file="$arg"; break; fi
    previous="$arg"
  done
  printf '%s\n' "APPLY:$(basename "$file")" >> "$PSQL_APPLIED"
  exit 0
fi
if [[ "$args" == *"-c"* ]]; then
  sql=""
  previous=""
  for arg in "$@"; do
    if [[ "$previous" == "-c" ]]; then sql="$arg"; break; fi
    previous="$arg"
  done
  case "$sql" in
    *"SELECT CASE WHEN"*) echo yes ;;
    *"SELECT count(*) FROM momken_schema_migrations"*) echo 0 ;;
    *"SELECT 1 FROM momken_schema_migrations WHERE version = "*)
      version="$(sed -n "s/.*version = '\([^']*\)'.*/\1/p" <<<"$sql")"
      grep -Fxq "$version" "$PSQL_LEDGER" && echo 1 || true
      ;;
    *"INSERT INTO momken_schema_migrations(version)"*)
      version="$(sed -n "s/.*VALUES ('\([^']*\)').*/\1/p" <<<"$sql")"
      [[ -n "$version" ]] && printf '%s\n' "$version" >> "$PSQL_LEDGER"
      ;;
  esac
fi
exit 0
PSQL
chmod +x "$tmp/bin/psql"

cat > "$tmp/migrations/031_legacy.sql" <<'SQL'
-- already present in the legacy schema
SQL
cat > "$tmp/migrations/032_external_mcp_integrations.sql" <<'SQL'
-- must be applied after the legacy baseline
SQL

PATH="$tmp/bin:$PATH" \
PSQL_LEDGER="$tmp/ledger" \
PSQL_APPLIED="$tmp/applied" \
DATABASE_URL="postgres://test:test@127.0.0.1/test?sslmode=disable" \
MIGRATIONS_DIR="$tmp/migrations" \
  sh "$ROOT_DIR/deploy/scripts/db-migrate.sh" true

grep -Fxq "031_legacy.sql" "$tmp/ledger"
grep -Fxq "032_external_mcp_integrations.sql" "$tmp/ledger"
grep -Fxq "APPLY:032_external_mcp_integrations.sql" "$tmp/applied"
if grep -Fq "APPLY:031_legacy.sql" "$tmp/applied"; then
  echo "legacy migration 031 was unexpectedly re-applied" >&2
  exit 1
fi

echo "database migration legacy-baseline regression test passed"
