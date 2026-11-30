# Outbound Connector — Implementation Plan

**Spec:** `docs/superpowers/specs/2026-12-01-outbound-connector-architecture.md`  
**Status:** Ready for phased execution.

## Guardrails

- Preserve current HTTP polling until WSS passes compatibility and rollout gates.
- Do not alter production services, firewall, sshd, enrollment credentials or network exposure during development.
- Use existing PostgreSQL migration system; never add SQLite.
- Keep Connector devices distinct from saved SSH hosts.
- Behavior changes follow RED → GREEN → REFACTOR.
- Never claim opaque SSH, mTLS, SSH CA, signed updates or performance targets without implementation and evidence.

## C0 — Discovery and threat model

1. Map current agent HTTP routes, task queue, persistence, enrollment, revocation and service installation.
2. Identify schema and owner/device authorization boundaries.
3. Inventory task kinds and current payload/time/output limits.
4. Threat model stolen token, replay, tenant confusion, malicious task, path escape, queue exhaustion, update compromise and network interception.
5. Produce current-state gap matrix and migration compatibility table.

**Exit:** reviewed architecture map; no runtime behavior changed.

## C1 — Versioned protocol core

1. Define typed envelope and protocol version.
2. Validate IDs, timestamps, expiry, capability, payload size and major version.
3. Add replay/idempotency storage interface and deterministic tests.
4. Add bounded concurrency and backpressure.
5. Define structured errors and cancellation semantics.

**Tests:** malformed/oversized/expired/replayed messages, unsupported versions, duplicate IDs, concurrency caps and cancellation.

## C2 — Outbound WebSocket transport

1. Add WSS client with standard TLS validation and optional rotatable pin configuration.
2. Implement authenticated hello/registration and heartbeat.
3. Implement jittered exponential reconnect and context cancellation.
4. Add request multiplexing and response correlation.
5. Add task cancellation and bounded stream chunks.
6. Add server session registry and stale-session cleanup.

**Tests:** network loss, API restart, expired credentials, concurrent IDs, heartbeat timeout, backpressure and no inbound listener.

## C3 — Capability and policy enforcement

1. Define capability registry and device grants in PostgreSQL.
2. Intersect advertised capabilities with owner grants and server policy for every task.
3. Bind tasks to policy version; reject stale/unauthorized policy state.
4. Add per-capability approval and rate limits.
5. Ensure audit excludes command text, file content and secrets.

**Tests:** cross-tenant isolation, revoked device, reduced grant, path/command restrictions, approval bypass and audit redaction.

## C4 — Durable jobs and monitoring

1. Persist job metadata and state transitions.
2. Implement safe process-group start/stop/status and bounded output.
3. Define restart recovery without replaying unsafe commands.
4. Collect Linux metrics from /proc and filesystem APIs.
5. Persist samples and expose stale/current state.

**Tests:** agent restart, reconnect, timeout, process cleanup, output caps, metric parsing and stale sample semantics.

## C5 — Installation and systemd hardening

1. Build Linux amd64/arm64 artifacts.
2. Create dedicated service user and restrictive config/state directories.
3. Add hardened systemd unit and inspectable install/uninstall scripts.
4. Add health and diagnostics that redact credentials.

**Tests:** install, upgrade, uninstall, permissions, restart and no listener.

## C6 — Signed self-update

1. Define signed release manifest and signing-key custody/rotation.
2. Verify signature/checksum before staging.
3. Atomically activate and health-check.
4. Roll back to last-known-good on failure.
5. Require owner approval initially.

**Tests:** invalid signature/checksum, interrupted download, failed health check, downgrade and rollback.

## C7 — Security and performance release gate

1. Fuzz protocol parsing and filesystem path handling.
2. Run `go test -race ./...` and `go vet ./...`.
3. Build Linux amd64 and arm64.
4. Measure idle RSS/CPU, heartbeat latency, reconnect and concurrent task behavior.
5. Verify no inbound listener on test host.
6. Verify compatibility with polling agent and SSH host features.
7. Publish evidence and limitations.

## Execution rule

Complete one phase at a time. Do not start the next phase until its tests and exit criteria pass. Record commit/reference, test output and unresolved risks after every phase.