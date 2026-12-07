#!/usr/bin/env bash
set -euo pipefail
SCRIPT="$(cd "$(dirname "$0")/.." && pwd)/apps/web/public/install.sh"
grep -Fq 'SERVER_URL="https://dev.terminal.momken.com"' "$SCRIPT" || { echo "wrong default server URL" >&2; exit 1; }
bash "$SCRIPT" --help >/dev/null
if bash "$SCRIPT" >/dev/null 2>&1; then echo "missing token was accepted" >&2; exit 1; fi
if bash "$SCRIPT" --token invalid >/dev/null 2>&1; then echo "invalid token was accepted" >&2; exit 1; fi
out=$(bash "$SCRIPT" --token mtenroll_test --server http://example.com 2>&1 || true)
[[ "$out" == *"Server URL must use HTTPS"* ]] || { echo "non-loopback HTTP was not rejected" >&2; exit 1; }
out=$(bash "$SCRIPT" --token mtenroll_test --server http://127.0.0.1:3000 2>&1 || true)
[[ "$out" == *"Run with sudo"* ]] || { echo "localhost development URL was not accepted" >&2; exit 1; }
echo "installer argument tests passed"
