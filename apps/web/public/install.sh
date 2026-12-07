#!/usr/bin/env bash
set -Eeuo pipefail
SERVER_URL="https://terminal.momken.com"
TOKEN=""
usage() { echo 'Usage: install.sh --token ONE_TIME_ENROLLMENT_CODE [--server HTTPS_URL]'; }
while (($#)); do case "$1" in --token) [[ $# -ge 2 ]] || { usage >&2; exit 2; }; TOKEN="$2"; shift 2 ;; --server) [[ $# -ge 2 ]] || { usage >&2; exit 2; }; SERVER_URL="$2"; shift 2 ;; -h|--help) usage; exit 0 ;; *) echo "Unknown option: $1" >&2; usage >&2; exit 2 ;; esac; done
[[ -n "$TOKEN" ]] || { echo "Missing --token" >&2; usage >&2; exit 2; }
[[ "$TOKEN" =~ ^mtenroll_[A-Za-z0-9_-]+$ ]] || { echo "Invalid enrollment token format" >&2; exit 2; }
if [[ ! "$SERVER_URL" =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?(/[^[:space:]]*)?$ && ! "$SERVER_URL" =~ ^http://(127\.0\.0\.1|localhost)(:[0-9]+)?(/[^[:space:]]*)?$ ]]; then echo "Server URL must use HTTPS (HTTP is allowed only for localhost development)" >&2; exit 2; fi
if [[ "$EUID" -ne 0 ]]; then echo "Run with sudo: curl -fsSL $SERVER_URL/install.sh | sudo bash -s -- --token YOUR_TOKEN" >&2; exit 1; fi
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
command -v systemctl >/dev/null || { echo "This installer requires systemd" >&2; exit 1; }
[[ "$(uname -s)" == Linux ]] || { echo "Only Linux is supported" >&2; exit 1; }
case "$(uname -m)" in x86_64|amd64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;; esac
BASE="${SERVER_URL%/}"; BINARY_URL="${BASE}/downloads/momken-terminal-agent-linux-${ARCH}"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
echo "Downloading Momken Terminal Agent ($ARCH)..."
curl --proto "=https,http" --tlsv1.2 -fsSL "$BINARY_URL" -o "$TMP/momken-terminal-agent"
chmod 0755 "$TMP/momken-terminal-agent"
install -d -m 0755 /usr/local/bin; install -m 0755 "$TMP/momken-terminal-agent" /usr/local/bin/momken-terminal-agent
install -d -m 0700 /etc/momken-terminal
echo "Registering this device..."
/usr/local/bin/momken-terminal-agent enroll --server "$BASE" --code "$TOKEN" --config /etc/momken-terminal/agent.json
chmod 0600 /etc/momken-terminal/agent.json
cat > /etc/systemd/system/momken-terminal-agent.service <<'UNIT'
[Unit]
Description=Momken Terminal Device Agent
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
User=root
Group=root
ExecStart=/usr/local/bin/momken-terminal-agent run --config /etc/momken-terminal/agent.json
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload; systemctl enable --now momken-terminal-agent.service
if systemctl is-active --quiet momken-terminal-agent.service; then echo "Installation complete. Agent is running and enabled at boot."; else echo "Agent failed to start. Check journalctl -u momken-terminal-agent." >&2; exit 1; fi
