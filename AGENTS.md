# Agent Instructions — Momken Terminal

These instructions apply to the entire repository. Follow them before making code, UI, database, deployment, or documentation changes.

## Product and scope

- Momken Terminal is a self-hosted, web-first SSH/SFTP and infrastructure workspace with an outbound Linux agent and an MCP interface.
- Keep the product focused on four primary work areas: Devices, Terminal, Files, and AI Agents / MCP. Monitoring, jobs, alerts, tunnels, keys, and host trust are supporting capabilities within those areas.
- Preserve Arabic/English localization, RTL/LTR correctness, responsive layouts, and accessibility.
- Read `DESIGN.MD` before changing UI, interaction patterns, architecture, or security boundaries. Read relevant specifications under `docs/superpowers/` before implementing a feature already described there.

## Repository map

- `apps/web/`: Next.js App Router, React, TypeScript, Tailwind CSS v4, shadcn/ui components and browser tests.
- `services/api/`: Go HTTP API, MCP Streamable HTTP server, SSH/SFTP orchestration, outbound agent coordination, PostgreSQL access and migrations.
- `services/api/cmd/api/`: API entry point.
- `services/api/cmd/agent/`: outbound Linux agent entry point.
- `services/api/internal/`: domain packages and API implementation.
- `services/api/migrations/`: ordered PostgreSQL schema migrations. Inspect the directory before assuming the next migration number.
- `docs/`: roadmap, security guidance, feature specs and implementation plans.
- `deploy/`: deployment assets and generated binaries. Do not overwrite or delete backups or deployment artifacts as cleanup unless explicitly requested.

## Non-negotiable engineering rules

1. **Preserve user work.** Inspect `git status` and relevant diffs before editing. Do not use `git reset`, `git checkout --`, `git clean`, force-push, or broad revert commands. Never discard unrelated or uncommitted changes.
2. **Scope remote operations.** The authorized development target is the Momken Development host only. Do not run commands against other devices or production systems. Do not infer authorization to change a different host from a project URL or saved host entry.
3. **Secrets stay secret.** Never print, commit, log, expose, or copy `.env` contents, bearer tokens, OAuth codes, SSH private keys, passwords, enrollment codes, or encryption keys. `.env` is private and must remain untracked. Use `.env.example` with placeholders for documented configuration.
4. **Database policy.** PostgreSQL is the only supported application database. Do not add SQLite or an embedded database fallback. Schema changes require a new ordered SQL migration; do not rewrite an already-applied migration.
5. **Security boundaries fail closed.** Preserve strict SSH host-key verification, host/user ownership checks, token scopes, host/path/command allowlists, approval policy, OAuth resource binding, audit records, download expiry and single-use semantics. Never bypass these checks to make a test or demo pass.
6. **Remote file safety.** Validate and canonicalize paths; reject traversal and unsafe symlink behavior. Keep file-size limits, checksum/version checks, atomicity and backup behavior intact. Do not expose arbitrary server filesystem access through the browser or MCP.
7. **No fabricated infrastructure state.** Dashboards and status indicators must use real API data. Represent unavailable or empty data explicitly; never invent live metrics, service state, jobs or devices.
8. **Use existing UI primitives.** Prefer installed shadcn/ui components in `apps/web/src/components/ui`. Do not add a competing component library or custom-styled native controls when a shared primitive exists. Use semantic design tokens from `globals.css`.
9. **Keep changes focused.** Avoid unrelated refactors, dependency upgrades, destructive cleanup, or deployment changes while implementing a feature.
10. **No premature success claims.** Report what was actually tested and deployed. Distinguish unit, integration, browser and live authenticated end-to-end verification.

## Required workflow

1. Inspect repository state: `git status --short`, relevant source, tests, docs and migration history.
2. Clarify the existing contract before changing behavior. For behavior changes and bug fixes, use test-driven development: add a failing regression test, implement the smallest fix, then refactor.
3. Keep tests close to the code and cover authorization failures, invalid input, boundaries, concurrency and failure cleanup where relevant.
4. Run focused tests during development, then relevant full checks below. Do not claim a check passed unless its command completed successfully.
5. Run `git diff --check` and inspect the final diff. Preserve unrelated changes.
6. For UI changes, check Arabic RTL and English LTR, mobile and desktop behavior, keyboard access, loading/empty/error states, and semantic labels.
7. For database changes, verify migration ordering and upgrade behavior against a separate test database. Never point destructive tests at the application database.
8. For deployment, verify the exact target, inspect service configuration without printing secrets, build first, preserve a rollback copy, restart only the relevant service, and check health afterward. Do not change public DNS, TLS, reverse-proxy exposure, or production services unless explicitly requested.

## Standard commands

Run commands from the relevant module directory. Use the shared build wrapper for heavy builds when available.

### Go API and agent

```bash
cd services/api
go test ./...
go vet ./...
# API binary build, from services/api:
momken-build -- go build -o ../../deploy/bin/momken-terminal-api ./cmd/api
```

### Web application

```bash
cd apps/web
npm test
npm run lint
npx tsc --noEmit
momken-build -- npm run build
```

### Repository hygiene

```bash
git status --short
git diff --check
git diff --stat
```

Do not run `npm install`, update lockfiles, or upgrade dependencies unless the task requires it.

## API and data conventions

- Keep HTTP handlers thin; put reusable domain logic in the relevant `services/api/internal/` package.
- Validate request input at the boundary and return bounded, non-sensitive errors.
- Use context-aware database and network operations with explicit timeouts and cancellation.
- Use parameterized SQL. Keep migrations forward-only and idempotent where practical.
- Do not store raw agent tokens, OAuth tokens, private keys, passwords or one-time download tokens; persist hashes or encrypted material according to the existing subsystem.
- Audit privileged operations without recording secret contents, terminal input, file contents or raw credentials.
- MCP tools must declare and enforce their scope and host restrictions server-side; UI visibility is not authorization.
- Keep SSH/SFTP and outbound-agent behavior consistent where the product exposes the same operation through both transports; document transport-specific limits.

## Frontend conventions

- Use TypeScript types for API payloads and avoid `any` unless an external boundary requires it and is narrowed immediately.
- Keep server and client components separated intentionally; add `"use client"` only when browser state or interaction requires it.
- Use shared localization patterns and explicit direction (`dir`) where needed.
- Use accessible labels for icon-only controls; status must not rely on color alone.
- Avoid state updates inside effects when a derived value or event-driven update is sufficient. Guard asynchronous effects against stale responses and unmounts.
- Do not put secrets in URLs, browser storage, client logs, analytics or toast messages.

## Documentation conventions

- Keep `README.md` for setup, user-facing capabilities and operational notes.
- Keep `DESIGN.MD` as the product, architecture, security and UX design source of truth.
- Keep `AGENTS.md` focused on instructions for coding agents and repository workflows.
- Keep feature specs and implementation plans under `docs/superpowers/specs/` and `docs/superpowers/plans/`.
- Update docs when behavior, limits, endpoints, migrations or security guarantees change. Do not document planned work as shipped.
- Use exact filenames and case. Avoid creating both `DESIGN.md` and `DESIGN.MD`; the canonical filename is `DESIGN.MD`.
