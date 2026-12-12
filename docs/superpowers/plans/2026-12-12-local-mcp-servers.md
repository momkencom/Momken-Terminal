# Local MCP Servers — Implementation Plan

**Branch:** feat/local-mcp-servers  
**Base:** main  
**Status:** In progress

## Phase 1 — Contracts and persistence
- [x] Confirm both targets: enrolled device and Terminal API host.
- [x] Define stdio-only transport and shared MCP gateway.
- [ ] Add migration 030 for owner-scoped definitions, encrypted env, allowlists and runtime state.
- [ ] Add domain validation tests for target/host combinations, argv, cwd, env and limits.
- [ ] Add API management handlers and route tests.

## Phase 2 — Device Agent runtime
- [ ] Add versioned typed tasks for local MCP lifecycle, discovery and calls.
- [ ] Add bounded stdio process supervisor without shell invocation.
- [ ] Add cancellation, timeout, output limits, stderr redaction and cleanup tests.
- [ ] Add Agent result correlation and runtime reconciliation.

## Phase 3 — Terminal-host runtime
- [ ] Add dedicated unprivileged runner and private Unix socket IPC.
- [ ] Add executable/cwd allowlists, peer credential validation and resource limits.
- [ ] Keep disabled unless explicitly provisioned by operator.
- [ ] Add runner integration and failure-isolation tests.

## Phase 4 — MCP gateway and security
- [ ] Register list/discover/call gateway tools.
- [ ] Enforce owner, MCP scope, device grant, tool allowlist and approval checks.
- [ ] Add audit records without arguments, results or secrets.
- [ ] Test offline, revoked, disabled, unauthorized and oversized-call failures.

## Phase 5 — Web UI and verification
- [ ] Add Local MCP Servers management UI under AI Agents / MCP.
- [ ] Add target/device selectors, write-only secrets, tool allowlist and health states.
- [ ] Verify Arabic RTL, English LTR, mobile and desktop.
- [ ] Run focused Go tests, full Go tests, web tests, lint, TypeScript and diff checks.
- [ ] Open a draft PR; do not deploy production.

## Acceptance criteria
- A configured server can be started, discovered, called and stopped on either target.
- No device or host-local MCP process opens a public listener.
- MCP clients cannot supply arbitrary commands or bypass owner/token/device/tool grants.
- Secrets never appear in API reads, logs, audit summaries or tool descriptions.
- Process/task count, runtime, request and response sizes are bounded.
- Disable/delete/revoke terminates or schedules termination of the process.
- Host-local execution remains unavailable until a dedicated runner is provisioned and policy enables it.
