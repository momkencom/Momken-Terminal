# Local MCP Servers — Implementation Plan

**Branch:** feat/local-mcp-servers  
**Base:** main  
**Status:** In progress — host runner implementation added; host deployment verification pending

## Phase 1 — Contracts and persistence
- [x] Confirm both targets: enrolled device and Terminal API host.
- [x] Define stdio-only transport and shared MCP gateway.
- [x] Add migration 030 for owner-scoped definitions, encrypted env, allowlists and runtime state.
- [x] Add domain validation tests for target/host combinations, argv, cwd, env and limits.
- [x] Add initial owner-scoped list/create/delete API handlers and route registration (API integration tests still pending).

## Phase 2 — Device Agent runtime
- [x] Add versioned typed Agent tasks for discovery and calls (persistent lifecycle tasks remain pending).
- [x] Add bounded per-invocation stdio process bridge without shell invocation; persistent per-server supervisor remains pending.
- [x] Add cancellation, timeout, output/frame limits, stderr cap and process-group cleanup.
- [x] Reuse Agent task correlation/result queue; runtime inventory reconciliation remains pending.

## Phase 3 — Terminal-host runtime
- [x] Add dedicated Linux runner and private Unix socket IPC client/server.
- [x] Add executable/cwd allowlists, shell rejection, ELF-only executable policy, peer credential validation and resource limits.
- [x] Keep host-local execution disabled unless explicitly provisioned; require API peer UID and socket group GID.
- [ ] Add end-to-end runner/API integration and failure-isolation tests on a real host.

## Phase 4 — MCP gateway and security
- [x] Register list/discover/call gateway tools and route host-local discovery/calls through the private runner client.
- [x] Enforce owner, MCP scope, device grant, tool allowlist and exact-operation approval checks.
- [x] Add audit records without arguments, results or secrets.
- [ ] Test offline, revoked, disabled, unauthorized and oversized-call failures.

## Phase 5 — Web UI and verification
- [x] Add initial Local MCP Servers management UI under MCP access (responsive/RTL verification pending).
- [x] Add target/device selectors, write-only secrets, tool allowlist controls and runtime availability messaging.
- [ ] Verify Arabic RTL, English LTR, mobile and desktop.
- [ ] Re-run full Go tests/vet and web lint/tests/TypeScript after host-runner changes. The latest Actions attempts still fail before runner assignment (runner_id=0, no steps/logs); current code is not yet CI-verified.
- [ ] Open a draft PR; do not deploy production.

## Acceptance criteria
- A configured server can be started, discovered, called and stopped on either target.
- No device or host-local MCP process opens a public listener.
- MCP clients cannot supply arbitrary commands or bypass owner/token/device/tool grants.
- Secrets never appear in API reads, logs, audit summaries or tool descriptions.
- Process/task count, runtime, request and response sizes are bounded.
- Disable/delete/revoke terminates or schedules termination of the process.
- Host-local execution remains unavailable until a dedicated runner is provisioned and policy enables it.
