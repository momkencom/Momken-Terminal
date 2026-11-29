# Momken Terminal

A self-hostable, web-first infrastructure workspace inspired by modern SSH clients and agent-native terminal platforms.

## Product scope
- SSH terminal sessions with tabs, reconnect, scrollback and session restore
- Host folders, tags, snippets, per-host command history and jump hosts
- SFTP browser/editor and dual-pane transfers
- SSH key vault and key-agent boundary (private keys never reach browser JavaScript)
- Local and remote port forwarding
- PostgreSQL-first database workspace, with adapters for additional engines
- Fleet watch grid, server metrics, alerts and session recording/replay
- Scoped agent access through MCP, command policies and audit trail
- Arabic/English UI, RTL, responsive layouts

## Architecture
- apps/web: Next.js App Router, TypeScript, Tailwind and shadcn/ui
- services/api: Go HTTP/WebSocket API; owns auth boundaries, SSH, SFTP, jobs and policy enforcement
- PostgreSQL: durable application data; no SQLite
- WebSocket: interactive terminal I/O; browser never receives SSH private keys

## Development
API: cd services/api && go test ./... && go run ./cmd/api
Web: cd apps/web && npm install && npm run dev
The API defaults to 127.0.0.1:8081. Set API_ADDR to change it.