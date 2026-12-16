# Local MCP Servers — Engineering Specification

**Status:** Approved for implementation  
**Date:** 2026-12-12

## 1. Decision

Support both execution targets through one owner-scoped Local MCP Server registry:

- **Device-local:** run the configured MCP server process on an enrolled Agent device. The Agent supervises the process and bridges MCP JSON-RPC over stdio. No inbound listener is opened.
- **Terminal-host-local:** run the process on the Momken Terminal API host through a separate, dedicated unprivileged runner. Do not spawn user processes in HTTP handlers or the API process.

MCP clients continue connecting only to the existing Momken Terminal Streamable HTTP endpoint. Local servers are downstream backends, not public endpoints.

## 2. Goals and non-goals

Add, edit, enable, disable, test, list, remove, discover and invoke configured local MCP servers on either target. Preserve owner isolation, token scopes, device grants, approvals, audit and revocation. Initial transport is stdio only.

Do not expose arbitrary MCP ports, install packages automatically, use shell interpolation, inherit arbitrary environment, run privileged processes, or enable host-local execution by default. HTTP/SSE backends and resources/prompts are deferred.

## 3. Domain model

A definition contains: id, owner_user_id, name, description, target (device or terminal_host), host_id (required only for device), transport (stdio), executable path or approved executable ID, encrypted argv JSON, optional working directory, encrypted environment JSON, enabled flag, approval policy and timestamps. Both argv and environment are write-only in management responses.

Runtime state and discovered tool metadata are stored separately. Tool allowlists are explicit. Secrets are write-only and never returned in list/get responses.

Invocation authorization is the intersection of owner ownership, MCP token scopes, device grant and online/revocation state (device target), enabled state, per-server tool allowlist, approval policy and runtime policy.

## 4. Runtime architecture

### Device-local

The API dispatches versioned typed Agent tasks: local_mcp.start, local_mcp.stop, local_mcp.health, local_mcp.discover and local_mcp.call. The initial Agent bridge starts the registered executable for each discovery or tool-call task, without a shell, and terminates its process group after the response. It speaks MCP JSON-RPC over stdio, validates frames, correlates request IDs and enforces time/output caps. A persistent per-server supervisor with explicit start/stop/health remains a later phase; first release supports stateless stdio servers.

On reconnect, the Agent reports runtime inventory. The API reconciles state without replaying tool calls. Timed-out or disconnected calls are not automatically retried unless explicitly idempotent.

### Terminal-host-local

A separate local-mcp-runner process is provisioned on the API host. It communicates through a private Unix domain socket with restrictive ownership/mode and peer credential checks. It runs under a dedicated unprivileged OS identity, with executable and working-directory allowlists, minimal environment and process/resource limits.

Host-local definitions are rejected unless the runner is configured and healthy. Shared-host execution is an explicit operator capability and remains disabled by default.

## 5. MCP gateway surface

Register stable tools on the existing MCP server:
- local_mcp_servers_list
- local_mcp_server_tools_list
- local_mcp_tool_call

Calls use server_id and tool_name plus a bounded JSON arguments object. Namespaced discovery identifiers use local_mcp.<server_id>.<tool_name> to avoid collisions. Do not dynamically register arbitrary backend tools as top-level tools per request. Preserve backend isError semantics and return bounded structured results.

## 6. Management API

Authenticated browser routes:
- GET/POST /api/v1/mcp/local-servers
- GET/PUT/DELETE /api/v1/mcp/local-servers/{id}
- POST /api/v1/mcp/local-servers/{id}/enable
- POST /api/v1/mcp/local-servers/{id}/disable
- POST /api/v1/mcp/local-servers/{id}/test
- GET /api/v1/mcp/local-servers/{id}/tools

Every query is owner-scoped. Device target must reference an owner-owned enrolled Agent-capable host. Host-local target requires operator policy and a healthy runner. Environment values are write-only.

## 7. Persistence

Add ordered migration 030_local_mcp_servers.sql for owner-scoped definitions, target/transport constraints, encrypted environment, device reference, timestamps, runtime state, tool allowlist and discovered metadata. Add owner/host/target indexes. Validate and size-limit JSON before persistence. Do not treat discovered schemas as executable instructions.

## 8. Security requirements

- Never parse or invoke a shell; use exec.CommandContext with argv.
- Require approved executable paths or registered executable IDs; reject unapproved relative paths.
- Validate argv count/length, env key/value sizes, cwd roots, JSON depth, frame size, tool input/output, process lifetime and concurrency.
- Inherit only a minimal explicit environment.
- Bind every Agent task to device, owner, task ID, expiry and capability.
- Encrypt environment with the existing secretbox key; redact secrets from logs and audit.
- Audit actor, server, target, tool, approval, outcome and duration; omit raw args/results by default.
- Fail closed when disabled, offline, revoked, unhealthy or unauthorized.
- Disable/delete/revoke must stop or schedule termination of the process.
- Protect against JSON-RPC ID confusion, stdio injection, oversized frames, process floods and symlink escapes.
- Host-local execution is unavailable until the isolated runner is provisioned and enabled by an operator.

## 9. Initial limits

32 servers per owner; 8 running servers per Agent; 16 concurrent calls per server; 30-second tool timeout; 1 MiB request/response; 256 KiB environment JSON; 64 KiB per argument; 100 discovered tools; 4 KiB tool descriptions; 64 KiB tool schema; 64 KiB stderr diagnostic tail. Limits may be lowered by policy.

## 10. UI

Add a Local MCP Servers view under AI Agents / MCP. Include target selector, device picker, executable/argv/cwd/environment editor, masked write-only secrets, enabled and health states, discovered tools, per-tool allowlist, and explicit test/start/stop/delete actions. Show a clear warning if host-local runtime is unavailable. Preserve shadcn primitives, RTL/LTR, keyboard accessibility and responsive states.

## 11. Rollout

1. Contracts, threat model, migration and validation tests.
2. Management API and owner-scoped persistence.
3. Device Agent stdio supervisor and typed task bridge.
4. Host-local runner and private IPC.
5. MCP gateway, audit and approval integration.
6. Web UI and end-to-end tests.
7. Enable host-local runtime only after operator provisioning and security review.

No production deployment is included.
