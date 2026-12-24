#!/usr/bin/env bash
set -Eeuo pipefail

# This deployment serves the production control plane at terminal.barakani.com.
SERVER_URL="${MOMKEN_TERMINAL_SERVER_URL:-https://terminal.barakani.com}"
TOKEN=""
INSTANCE=""
APP_NAME="${APP_NAME:-Momken Terminal}"
DRY_RUN=0

usage() {
  cat <<'USAGE'
Usage: install.sh --token ONE_TIME_ENROLLMENT_CODE [--server HTTPS_URL] [--instance development|production] [--app-name NAME] [--dry-run]

Development and production agents use separate binaries, credentials, config files,
and systemd services, so both can run on the same Linux device.
USAGE
}

while (($#)); do
  case "$1" in
    --token) [[ $# -ge 2 ]] || { usage >&2; exit 2; }; TOKEN="$2"; shift 2 ;;
    --server) [[ $# -ge 2 ]] || { usage >&2; exit 2; }; SERVER_URL="$2"; shift 2 ;;
    --instance) [[ $# -ge 2 ]] || { usage >&2; exit 2; }; INSTANCE="$2"; shift 2 ;;
    --app-name) [[ $# -ge 2 ]] || { usage >&2; exit 2; }; APP_NAME="$2"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 2 ;;
  esac
done

[[ -n "$TOKEN" ]] || { echo "Missing --token" >&2; usage >&2; exit 2; }
[[ -n "${APP_NAME//[[:space:]]/}" && ${#APP_NAME} -le 80 ]] || { echo "APP_NAME must be 1-80 non-whitespace characters" >&2; exit 2; }
if printf "%s" "$APP_NAME" | LC_ALL=C grep -q '[[:cntrl:]%\\]'; then
  echo "APP_NAME must not contain control characters, percent signs, or backslashes" >&2
  exit 2
fi
APP_SLUG="$(printf "%s" "$APP_NAME" | tr "[:upper:]" "[:lower:]" | sed -E "s/[^a-z0-9]+/-/g; s/^-+//; s/-+$//")"
[[ -n "$APP_SLUG" ]] || { echo "APP_NAME must contain letters or numbers" >&2; exit 2; }
[[ "$TOKEN" =~ ^mtenroll_[A-Za-z0-9_-]+$ ]] || { echo "Invalid enrollment token format" >&2; exit 2; }

if [[ ! "$SERVER_URL" =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?(/[^[:space:]]*)?$ && ! "$SERVER_URL" =~ ^http://(127\.0\.0\.1|localhost)(:[0-9]+)?(/[^[:space:]]*)?$ ]]; then
  echo "Server URL must use HTTPS (HTTP is allowed only for localhost development)" >&2
  exit 2
fi

BASE="${SERVER_URL%/}"
SERVER_HOST="${BASE#*://}"
SERVER_HOST="${SERVER_HOST%%/*}"
SERVER_HOST="${SERVER_HOST%%:*}"

case "$INSTANCE" in
  dev|development) INSTANCE="development" ;;
  prod|production) INSTANCE="production" ;;
  "")
    case "$SERVER_HOST" in
      dev.terminal.momken.com|localhost|127.0.0.1) INSTANCE="development" ;;
      terminal.momken.com|terminal.barakani.com) INSTANCE="production" ;;
      *) echo "Unknown server host; pass --instance development or production" >&2; exit 2 ;;
    esac
    ;;
  *) echo "Invalid instance: use development or production" >&2; exit 2 ;;
esac

case "$SERVER_HOST:$INSTANCE" in
  dev.terminal.momken.com:production|terminal.momken.com:development|terminal.barakani.com:development)
    echo "The selected instance does not match the Terminal server hostname" >&2
    exit 2
    ;;
esac

if [[ "$INSTANCE" == "development" ]]; then
  INSTANCE_LABEL="Development"
  BINARY="/usr/local/bin/momken-terminal-agent-dev"
  CONFIG_DIR="/etc/momken-terminal/development"
  CONFIG="$CONFIG_DIR/agent.json"
  SERVICE="${APP_SLUG}-agent-development.service"
else
  INSTANCE_LABEL="Production"
  # Preserve the original production paths so existing installations upgrade in place.
  BINARY="/usr/local/bin/momken-terminal-agent"
  CONFIG_DIR="/etc/momken-terminal"
  CONFIG="$CONFIG_DIR/agent.json"
  SERVICE="${APP_SLUG}-agent.service"
fi

if [[ "$DRY_RUN" -eq 1 ]]; then
  printf 'Instance: %s\nServer: %s\nBinary: %s\nConfig: %s\nService: %s\n' \
    "$INSTANCE_LABEL" "$BASE" "$BINARY" "$CONFIG" "$SERVICE"
  exit 0
fi

if [[ "$EUID" -ne 0 ]]; then
  echo "Run with sudo: curl -fsSL $BASE/install.sh | sudo bash -s -- --token YOUR_TOKEN" >&2
  exit 1
fi
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
command -v systemctl >/dev/null || { echo "This installer requires systemd" >&2; exit 1; }
[[ "$(uname -s)" == Linux ]] || { echo "Only Linux is supported" >&2; exit 1; }

case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

BINARY_URL="$BASE/downloads/momken-terminal-agent-linux-$ARCH"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "Downloading Momken Terminal $INSTANCE_LABEL Agent ($ARCH)..."
curl --proto "=https,http" --proto-redir "=https" --tlsv1.2 -fsSL "$BINARY_URL" -o "$TMP/agent"
chmod 0755 "$TMP/agent"
install -d -m 0755 /usr/local/bin
install -m 0755 "$TMP/agent" "$BINARY"

install -d -m 0700 "$CONFIG_DIR"
echo "Registering $INSTANCE_LABEL Agent with $BASE..."
"$BINARY" enroll --server "$BASE" --code "$TOKEN" --config "$CONFIG"
chmod 0600 "$CONFIG"

cat > "/etc/systemd/system/$SERVICE" <<UNIT
[Unit]
Description=$APP_NAME $INSTANCE_LABEL Connector Agent
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
User=root
Group=root
ExecStart=$BINARY run --config $CONFIG
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
UNIT

systemctl daemon-reload
systemctl enable "$SERVICE"
systemctl restart "$SERVICE"
if systemctl is-active --quiet "$SERVICE"; then
  echo "$APP_NAME $INSTANCE_LABEL Agent installed and running."
  echo "Service: $SERVICE"
  echo "Config: $CONFIG"
else
  echo "$INSTANCE_LABEL Agent failed to start. Check journalctl -u $SERVICE." >&2
  exit 1
fi
