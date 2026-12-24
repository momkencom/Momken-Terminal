#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
OUTPUT_FILE="${1:-$ROOT_DIR/.env.coolify}"
ENVIRONMENT="${MOMKEN_ENVIRONMENT:-production}"

case "$ENVIRONMENT" in
  production)
    PUBLIC_ORIGIN="https://terminal.momken.com"
    VOLUME_PREFIX="momken-terminal-production"
    ;;
  development)
    PUBLIC_ORIGIN="https://terminal.momken.com"
    VOLUME_PREFIX="momken-terminal-development"
    ;;
  *)
    printf 'Unsupported MOMKEN_ENVIRONMENT: %s (use production or development)\n' "$ENVIRONMENT" >&2
    exit 2
    ;;
esac

if [[ -e "$OUTPUT_FILE" ]]; then
  printf 'Refusing to overwrite existing secrets file: %s\n' "$OUTPUT_FILE" >&2
  printf 'Back it up or choose another output path. This prevents accidental secret rotation.\n' >&2
  exit 1
fi

command -v openssl >/dev/null 2>&1 || {
  echo "OpenSSL is required. Install openssl and try again." >&2
  exit 1
}

umask 077
postgres_password="$(openssl rand -hex 32)"
credential_key="$(openssl rand -hex 32)"
mcp_admin_key="$(openssl rand -hex 32)"
local_admin_password="$(openssl rand -hex 32)"

cat > "$OUTPUT_FILE" <<EOF
# Generated locally. Never commit or share this file publicly.
POSTGRES_USER=momken_terminal
POSTGRES_PASSWORD=$postgres_password
POSTGRES_DB=momken_terminal
POSTGRES_VOLUME_NAME=${VOLUME_PREFIX}-pgdata
PREVIEW_ARTIFACTS_VOLUME_NAME=${VOLUME_PREFIX}-preview-artifacts
EPHEMERAL_DOWNLOADS_VOLUME_NAME=${VOLUME_PREFIX}-ephemeral-downloads
CREDENTIAL_ENCRYPTION_KEY=$credential_key
MCP_ADMIN_KEY=$mcp_admin_key
MCP_PUBLIC_ORIGIN=$PUBLIC_ORIGIN
LOCAL_USER_EMAIL=admin@momken.com
LOCAL_ADMIN_PASSWORD=$local_admin_password
REGISTRATION_MODE=closed
EOF

chmod 600 "$OUTPUT_FILE"
printf 'Generated %s Coolify environment file: %s\n' "$ENVIRONMENT" "$OUTPUT_FILE"
printf 'MCP_PUBLIC_ORIGIN: %s\n' "$PUBLIC_ORIGIN"
printf 'Generated 64-character hex values for both keys and both passwords.\n'
printf 'Copy the values into the matching Coolify resource Environment Variables; do not commit this file.\n'
