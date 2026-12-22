# External MCP Integration Marketplace — Implementation Plan

**Branch:** feat/mcp-integration-marketplace
**Base:** main
**Status:** Phase 1 in progress — persistence schema, owner-scoped read/create/disconnect/tool-policy APIs, and initial HTTPS endpoint registration validation are implemented. No outbound connection is initiated yet.

## Phase 0 — Contract
- [x] Confirm the distinction between Momken's MCP server, Local MCP Servers (stdio), and outbound external MCP clients.
- [x] Define an owner-scoped marketplace and account-level connections.
- [x] Define Streamable HTTP-only first transport and SSRF/OAuth requirements.
- [ ] Verify GitHub and Gmail remote MCP endpoint/auth contracts from authoritative provider documentation before shipping catalog entries.

## Phase 1 — Persistence and endpoint policy
- [x] Add migration 032 for owner-scoped connections, encrypted credential ciphertext storage, discovered tools and per-tool enablement.
- [ ] Add strict endpoint validation, DNS pinning, redirect rejection and SSRF regression tests.
- [ ] Complete authenticated owner-scoped update APIs with write-only secrets. (List, create without credentials, disconnect, tool listing and tool enable/disable routes are implemented.)

## Phase 2 — MCP client runtime
- [ ] Verify the pinned Go SDK client/Streamable HTTP API and add a bounded, cancellation-aware client wrapper.
- [ ] Implement handshake, tool discovery and invocation with byte/time/concurrency limits.
- [ ] Add connection health and explicit reconnect behavior; never automatically replay non-idempotent calls.

## Phase 3 — Gateway and authorization
- [ ] Add stable integration discovery/call tools to the existing Momken MCP server.
- [ ] Enforce owner, token scope, connection state, per-tool allowlist, approval policy and audit on every call.
- [ ] Preserve remote error semantics while treating remote descriptions and schemas as untrusted data.

## Phase 4 — Marketplace UI
- [ ] Add a searchable catalog under AI Agents / MCP with provider details and accurate availability states. (A first external integration management panel is mounted beside Local MCP; it is registration-only, not a provider catalog.)
- [ ] Add account-level connect and discovered-tool allowlist management. (Registration and disconnect are available; remote connection and tool discovery remain disabled.)
- [ ] Verify Arabic RTL, English LTR, mobile, desktop, keyboard and loading/error/empty states. (Basic bilingual RTL/LTR registration, loading, empty and error states are implemented; full responsive/accessibility verification remains.)

## Verification
- API: focused package tests, then `cd services/api && go test ./... && go vet ./...`.
- Web: `cd apps/web && npm test && npm run lint && npx tsc --noEmit && npm run build`.
- Integration: use a local test MCP server and a separate test database; cover SSRF, DNS rebinding, auth leakage, cross-owner access, replay, timeout and oversized payloads.
- Do not deploy production as part of this feature.
