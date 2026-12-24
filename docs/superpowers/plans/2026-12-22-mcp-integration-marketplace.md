# External MCP Integration Marketplace — Implementation Plan

**Branch:** feat/mcp-integration-marketplace
**Base:** main
**Status:** Phase 1 in progress — persistence schema, owner-scoped APIs, endpoint registration validation, and a standalone DNS-pinned outbound HTTP client primitive are implemented. The client is not wired into MCP runtime; no external connection is initiated by the API.

## Phase 0 — Contract
- [x] Confirm the distinction between Momken's MCP server, Local MCP Servers (stdio), and outbound external MCP clients.
- [x] Define an owner-scoped marketplace and account-level connections.
- [x] Define Streamable HTTP-only first transport and SSRF/OAuth requirements.
- [ ] Verify GitHub and Gmail remote MCP endpoint/auth contracts from authoritative provider documentation before shipping catalog entries.

## Phase 1 — Persistence and endpoint policy
- [x] Add migration 032 for owner-scoped connections, encrypted credential ciphertext storage, discovered tools and per-tool enablement.
- [x] Add a standalone outbound client primitive with HTTPS-only validation, DNS answer screening, pinned IP dialing, proxy bypass, redirect rejection, bounded timeouts/connections and SSRF regression tests. Registration and runtime integration still require review before enabling connections.
- [ ] Complete authenticated owner-scoped update APIs with write-only secrets. (List, create without credentials, disconnect, tool listing and tool enable/disable routes are implemented.)

## Phase 2 — MCP client runtime
- [ ] Verify the pinned Go SDK client/Streamable HTTP API and integrate the safe HTTP client as a bounded, cancellation-aware transport wrapper.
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

## Deployment preparation
- [x] Fix legacy migration baselining so existing schemas are marked through migration 031 only; migration 032 and later files remain eligible to execute.
- [x] Make the production backup path portable/configurable and ensure the Makefile invokes it from the repository root.
- [x] Add deployment preflight checks requiring the MCP public origin to exactly match the deployment URL and requiring a valid bootstrap email.
- [x] Document production DNS/TLS, environment, SSH known_hosts, health/smoke, backup/restore and rollback checks.
- [ ] Run production Compose build/config and a real staging deploy against a disposable database/host before production rollout.

## Verification
- Security transport: unit tests cover public/private/reserved IPv4 and IPv6 addresses, mixed DNS answers, resolver errors, and unsafe URL forms. Both Go API and Go tests workflows passed on commit `c5ee4995d4e9477696a28634f292cec92d728163`, including formatting, tests, race detector, vet and Linux Agent artifact verification. The follow-up Makefile path-hardening commit requires its own CI run.
- API: focused package tests, then `cd services/api && go test ./... && go vet ./...`.
- Web: `cd apps/web && npm test && npm run lint && npx tsc --noEmit && npm run build`.
- Integration: use a local test MCP server and a separate test database; cover SSRF, DNS rebinding, auth leakage, cross-owner access, replay, timeout and oversized payloads.
- Do not deploy production as part of this feature. The external MCP marketplace remains registration-only until runtime and security phases are complete.
