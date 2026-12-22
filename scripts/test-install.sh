#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/apps/web/public/install.sh"
run_plan() { bash "$SCRIPT" --token mtenroll_test --dry-run "$@"; }

dev="$(run_plan --server https://dev.terminal.momken.com)"
grep -Fq 'Instance: Development' <<<"$dev"
grep -Fq 'Server: https://dev.terminal.momken.com' <<<"$dev"
grep -Fq 'Binary: /usr/local/bin/momken-terminal-agent-dev' <<<"$dev"
grep -Fq 'Config: /etc/momken-terminal/development/agent.json' <<<"$dev"
grep -Fq 'Service: momken-terminal-agent-development.service' <<<"$dev"

prod="$(run_plan --server https://terminal.momken.com)"
grep -Fq 'Instance: Production' <<<"$prod"
grep -Fq 'Binary: /usr/local/bin/momken-terminal-agent' <<<"$prod"
grep -Fq 'Config: /etc/momken-terminal/agent.json' <<<"$prod"
grep -Fq 'Service: momken-terminal-agent.service' <<<"$prod"

explicit="$(run_plan --server https://custom.example.com --instance development)"
grep -Fq 'Instance: Development' <<<"$explicit"

loopback="$(run_plan --server http://127.0.0.1:3000)"
grep -Fq 'Instance: Development' <<<"$loopback"
grep -Fq 'Server: http://127.0.0.1:3000' <<<"$loopback"

if run_plan --server https://dev.terminal.momken.com --instance production >/dev/null 2>&1; then
  echo "development host accepted production instance" >&2; exit 1
fi
if run_plan --server https://terminal.momken.com --instance development >/dev/null 2>&1; then
  echo "production host accepted development instance" >&2; exit 1
fi
if run_plan --server https://unknown.example.com >/dev/null 2>&1; then
  echo "unknown host was accepted without an explicit instance" >&2; exit 1
fi
if bash "$SCRIPT" --token mtenroll_test --server http://example.com --dry-run >/dev/null 2>&1; then
  echo "non-loopback HTTP was accepted" >&2; exit 1
fi
if bash "$SCRIPT" --token invalid --dry-run >/dev/null 2>&1; then
  echo "invalid enrollment token was accepted" >&2; exit 1
fi

# Prevent regressions that allow an HTTPS binary download to downgrade on redirect.
grep -Fq 'curl --proto "=https,http" --proto-redir "=https"' "$SCRIPT" || {
  echo "Agent download must allow HTTP only for the initial localhost URL and HTTPS-only redirects" >&2
  exit 1
}

bash -n "$SCRIPT"
echo "dual-instance installer tests passed"
