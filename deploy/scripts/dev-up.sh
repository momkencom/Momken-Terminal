#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
docker compose --env-file .env -f deploy/development/compose.yaml up -d
UNIT_DIR="$HOME/.config/systemd/user"
mkdir -p "$UNIT_DIR"
for unit in momken-terminal-api.service momken-terminal-web.service; do
  if [ -f "$UNIT_DIR/$unit" ]; then
    cp -a "$UNIT_DIR/$unit" "$UNIT_DIR/$unit.pre-environment-split"
  fi
  install -m 0644 "deploy/systemd/$unit" "$UNIT_DIR/$unit"
done
systemctl --user daemon-reload
systemctl --user enable --now momken-terminal-api.service momken-terminal-web.service
echo "Development: http://127.0.0.1:3200 (SSH tunnel only)"
