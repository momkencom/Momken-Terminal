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

- `apps/web`: Next.js App Router, TypeScript and Tailwind UI
- `services/api`: Go HTTP API; owns database access, credential encryption and future SSH/SFTP sessions
- PostgreSQL 17: durable application data; no SQLite
- AES-256-GCM: host credentials are encrypted before persistence and never returned by API responses

## Local development

1. Copy `.env.example` to `.env` and set a random PostgreSQL password plus a 32-byte encryption key (`openssl rand -hex 32`). Keep `.env` private; it is git-ignored.
2. Start PostgreSQL 17 on `127.0.0.1:5433` (the development server uses an isolated `momken-terminal-postgres` container and `momken-terminal-pgdata` volume).
3. Apply `services/api/migrations/001_initial.sql`.
4. Start the API: `cd services/api && go run ./cmd/api`.
5. Start the web app: `cd apps/web && npm install && npm run dev`.

The API defaults to `127.0.0.1:8081`; Next.js proxies `/api/*` to it. The current local single-user API is intentionally loopback-only and is not ready for public exposure. Production deployment requires account authentication, TLS, CSRF/origin controls and per-user authorization before binding the API publicly.

## Checks

- API: `cd services/api && go test ./...`
- Web: `cd apps/web && npm run lint && npm run build`
