# Momken Terminal Individual Hybrid Workspace — Implementation Plan

> **For agentic workers:** Use the superpowers executing-plans workflow for native execution, or subagent-driven-development for independently reviewed task execution. Track each task with checkbox syntax.

**Goal:** Bring the existing Momken Terminal repository into conformance with the approved individual-account, single-hybrid-device, capability-aware MCP design.

**Architecture:** Preserve Next.js, Go, and PostgreSQL. Keep user_id as the ownership boundary, one host/device identity for Agent and SSH, and shared policy and operation contracts above channel-specific adapters. Deliver in independently testable workstreams.

**Tech Stack:** Go 1.25, PostgreSQL migrations, Next.js App Router, TypeScript, MCP Go SDK, existing Agent protocol and SSH/SFTP implementation.

**Spec:** docs/superpowers/specs/2026-12-02-individual-hybrid-terminal-design.md

## Global Constraints

- Individual accounts only; no organizations, teams, membership, role hierarchy, or shared devices.
- Every user-owned resource and asynchronous job is scoped to its owner.
- One Device identity can expose Agent and SSH channels; Agent is preferred and SSH is capability-aware fallback.
- Never replay an uncertain write/command after reconnect.
- Preserve existing MCP tool names and compatible schemas.
- Enforce authorization in Go API handlers, never only in the UI.
- Use PostgreSQL migrations; no SQLite.
- DEV only; do not modify Production, commit, or push.
- Preserve all pre-existing working-tree changes.

## Review Focus

1. Cross-user IDOR through REST, MCP, job polling, approvals, notifications, and background cleanup.
2. Agent online but missing a capability while SSH can perform it; ensure per-capability fallback.
3. Both channels fail during a write; ensure operation remains uncertain and is not replayed.
4. Concurrent conflicting operations against the same Device/path/service; ensure bounded execution and deterministic conflict behavior.
5. Secret-bearing command arguments, file contents, SMTP credentials, and API tokens appearing in audit, errors, notifications, or MCP results.

---

## Workstream 0 — Current-state discovery and compatibility map

### Task 0.1: Map existing behavior

**Files:** read-only review of services/api/internal/httpapi/, services/api/internal/terminal/, services/api/migrations/, apps/web/src/, .env.example, README.md, and current DEV service configuration.

- [x] Inventory all MCP tools and their required scopes, policy checks, approval gates, channel selection, and audit behavior.
- [x] Inventory REST routes and verify owner filters in reads, writes, jobs, and background workers.
- [x] Map authentication, registration configuration, password handling, SMTP configuration, and session lifecycle.
- [x] Map Agent enrollment, host/device linking, channel health, capability discovery, and SSH fallback.
- [x] Map monitoring, alerts, notification delivery, retention, and cleanup jobs.
- [x] Produce a gap matrix: existing / partial / missing / unsafe, with exact file and test references.

**Exit:** reviewed gap matrix; no runtime behavior changed.

## Workstream 1 — Individual account and ownership integrity

### Task 1.1: Lock down personal ownership

**Files:** determine exact affected files from Task 0.1; likely services/api/internal/httpapi/ and PostgreSQL migration/tests.

- [x] Add failing two-user PostgreSQL tests for representative REST owner-scoped resources (hosts, MCP tokens, approvals, jobs), retaining existing MCP session/SSH-key isolation tests; record resources without dedicated routes/tests.
- [x] Verify the regression test exposes the pre-fix session-owner mismatch.
- [x] Use authenticated session identity for guarded REST request ownership while preserving owner filters at SQL boundaries.
- [x] Run focused PostgreSQL integration tests and go test ./....

### Task 1.2: Registration mode and SMTP

**Files:** determine from auth/config map; likely API config/auth handlers, environment examples, web registration flow, and mail service tests.

- [x] Add tests for open registration and invitation-only/closed registration behavior, including environment override precedence.
- [x] Add tests for SMTP configuration validation and safe failure when delivery is unavailable.
- [x] Implement only missing configuration and delivery behavior; do not add phone number or social sign-in.
- [x] Verify password/session behavior and that no account can access another user's resources.

## Workstream 2 — Capability-aware hybrid execution

### Task 2.1: Capability registry and selection contract

**Files:** services/api/internal/httpapi/device_channel.go, its tests, Agent protocol packages, and existing SSH/Agent adapters (confirm exact symbols during discovery).

- [ ] Add failing tests for Agent preferred when capable, SSH fallback when Agent is offline, SSH fallback when Agent lacks a capability, and typed failure when neither supports it.
- [ ] Define a channel-neutral capability/operation contract and normalized result/error type.
- [ ] Implement per-operation selection without creating a second Device record.
- [ ] Preserve strict SSH host-key verification and apply the same owner/policy checks before either adapter executes.

### Task 2.2: Capability discovery

**Files:** Agent protocol/capability reporting and host/device API models identified in Task 0.1.

- [ ] Add tests for OS, installed-tool, permission, and supported-capability discovery, including stale and partial reports.
- [ ] Implement bounded capability reporting and refresh semantics.
- [ ] Surface channel availability separately from capability support.
- [ ] Verify stale Agent state does not prevent safe SSH fallback.

### Task 2.3: Durable operation lifecycle

**Files:** existing services/api/internal/httpapi/jobs.go, remote_jobs migrations, Agent command/task code, and corresponding UI operation views (confirm exact names during discovery).

- [ ] Add tests for queued/running/succeeded/failed/cancelled/uncertain states and owner-scoped polling.
- [ ] Add tests for bounded concurrency and serialization of conflicting operations.
- [ ] Add tests proving reconnect restores observation but does not replay uncertain writes/commands.
- [ ] Implement missing durable state, cancellation, timeout/output limits, and recovery semantics.
- [ ] Verify synchronous short operations retain compatible MCP behavior.

## Workstream 3 — Authorization, approvals, secrets, and audit

### Task 3.1: Unified policy enforcement

**Files:** services/api/internal/httpapi/mcp.go, all MCP tool handlers, authorization helpers, and scope/policy tests.

- [ ] Build a complete MCP tool matrix: read/write/exec/destructive, target resource, required scope, policy rule, approval requirement, channel capability, and audit event.
- [ ] Add failing tests for any tool bypassing owner, scope, device, command/path, or approval checks.
- [ ] Route all tools through shared policy evaluation before side effects.
- [ ] Keep safe defaults read-only; require explicit owner policy for privileged operations.

### Task 3.2: Approval integrity

**Files:** existing MCP approval schema, handlers, and tests.

- [ ] Test approval binding to actor, token, Device, tool, exact payload digest, expiry, and single-use consumption.
- [ ] Test concurrent consumption, replay, expiry, revoked credentials, and channel fallback after approval.
- [ ] Fix only gaps demonstrated by tests.
- [ ] Ensure approval is revalidated immediately before the side effect.

### Task 3.3: Secrets and audit

**Files:** existing secretbox, keyvault, audit helpers, MCP result/error builders, and log/notification code.

- [ ] Add tests for secret redaction in logs, audit metadata, API errors, MCP results, and notifications.
- [ ] Verify encryption-at-rest and rotation/revocation paths for stored credentials and API tokens.
- [ ] Ensure audit captures actor, Device, tool, selected channel, policy/approval decision, outcome, duration, and safe metadata.
- [ ] Prevent ordinary application paths from editing or deleting audit history.

## Workstream 4 — Device and MCP workbench UX

### Task 4.1: Device inventory and details

**Files:** existing dashboard/device components and API response models, identified during discovery.

- [ ] Add UI tests for one row/card per Device, separate Agent/SSH channel states, capability status, and meaningful offline states.
- [ ] Implement grouped channel health and capability details without duplicating Device identities.
- [ ] Verify Arabic RTL, English LTR, keyboard access, mobile, and desktop layouts.

### Task 4.2: MCP workbench

**Files:** existing MCP/admin pages and shared UI components, identified during discovery.

- [ ] Add tests for tool selection, input validation, safe invocation, structured output/error, duration, selected channel, and fallback reason.
- [ ] Implement safe re-run only for operations explicitly classified as repeatable/read-only.
- [ ] Verify sensitive payloads are not persisted or rendered into unsafe logs.

## Workstream 5 — API, notifications, retention, and observability

### Task 5.1: OpenAPI 3.1 and API credentials

- [ ] Inventory all REST routes and define the supported public contract.
- [ ] Add contract validation for OpenAPI 3.1 coverage and schema/handler parity.
- [ ] Test owner-scoped, least-privilege API credentials, expiry, rotation, and revocation.
- [ ] Publish generated or maintained OpenAPI documentation.

### Task 5.2: Notifications and retention

- [ ] Add tests for in-app/email event delivery, owner preferences, retry behavior, and SMTP failure.
- [ ] Define retention classes for operational output, monitoring samples, ephemeral artifacts, and audit/security events.
- [ ] Add cleanup tests for expiry boundaries, owner isolation, and preservation of records under audit/security retention.
- [ ] Implement scheduled cleanup with bounded batches and observable results.

### Task 5.3: Monitoring and alerting

- [ ] Test Agent/SSH health, staleness, latency, resource sample bounds, alert deduplication, and recovery.
- [ ] Implement only missing telemetry and alert paths, with honest stale/unknown states.
- [ ] Verify monitoring never reports unsupported metrics as live.

## Workstream 6 — End-to-end DEV acceptance

- [ ] Run go test ./... and go test -race ./... for the API.
- [ ] Run frontend unit tests, ESLint, and optimized production build.
- [ ] Run PostgreSQL integration tests against the DEV database.
- [ ] Test every MCP read/write/exec tool with Agent online.
- [ ] Test every supported MCP tool with Agent offline and SSH available.
- [ ] Test Agent online but missing a capability while SSH supports it.
- [ ] Test both channels offline, reconnect, cancellation, conflict ordering, and no write replay.
- [ ] Test cross-user isolation, approvals, secret redaction, and audit.
- [ ] Perform Arabic RTL / English LTR responsive smoke checks on DEV.
- [ ] Produce a gap-closure report with test evidence and remaining limitations.

## Completion rule

Complete one task/workstream at a time. Do not mark a task complete without tests and evidence. No production deployment, commit, or push is included in this plan.
