# Momken Terminal Outbound Connector — Architecture Specification

**Status:** Proposed baseline; phase execution requires verification.  
**Date:** 2026-12-01  
**Scope:** Linux-first outbound Connector for private servers behind NAT/firewalls.

## 1. Decision

Build a dedicated Go Connector that initiates an authenticated outbound TLS connection to the Momken Terminal Control Plane. It opens no inbound listener, reconnects with bounded exponential backoff, advertises capabilities and executes only typed, authorized, bounded tasks.

Keep saved SSH hosts and enrolled Connector devices as distinct domain types with different trust, transport, capabilities and audit semantics.

## 2. Critical architecture distinction

Two models in the proposal are mutually distinct:

- **Opaque SSH relay:** forwards encrypted SSH bytes to local sshd; Connector cannot inspect commands, terminal content, SFTP payloads or collect semantic task results.
- **Managed system agent:** receives typed tasks and performs local operations; command text and payloads necessarily exist in plaintext in Connector memory.

Momken Terminal will use the **managed system agent** for typed capabilities. An independently permissioned opaque SSH relay may be added later. Never claim end-to-end opaque SSH for managed tasks. Never install, start or reconfigure sshd silently.

## 3. Goals and non-goals

Goals: outbound-only operation behind NAT; single-use enrollment; per-device identity and revocation; versioned multiplexed task protocol; capability negotiation; reconnect/heartbeat/cancellation; hardened Linux service; signed updates; Linux amd64/arm64 support.

Initial non-goals: replacing existing direct SSH; automatic sshd setup; bundled RDP/VNC; arbitrary privileged commands or database queries; unsigned self-updates; unverified resource guarantees.

## 4. Runtime topology

```
Browser / MCP Client
       |
Next.js same-origin proxy
       |
Go Control Plane ----- PostgreSQL (identity, grants, tasks, audit, metrics)
       ^                         |
       | authenticated outbound WSS
       |
Remote Connector (systemd; no listener)
  |          |          |          |
commands   files       jobs     metrics
```

The Control Plane is the authorization point. Each task binds device, tenant, task ID, expiry, capability, policy version and bounded parameters. Connector checks are defense in depth, not a replacement for server authorization.

## 5. Transport and protocol

- Initial transport: WebSocket over HTTPS/TLS through existing ingress.
- Use standard TLS certificate validation. Optional pinning must support overlapping pins and rotation; no brittle single-leaf pin.
- Connector initiates the connection; no inbound listener.
- Heartbeat default 30 seconds, configurable with jitter.
- Reconnect with exponential backoff and full jitter, bounded 1 second–5 minutes; reset after stable connection.
- Bound frames, payloads, concurrency, queues and stream sizes. Large transfers use chunks, checksums and resumable metadata.

Use JSON-RPC 2.0 semantics with a versioned typed envelope. Required fields: `jsonrpc`, `id`, `method`, `protocol_version`, `device_id`, `issued_at`, `expires_at`, `capability`, `policy_version`, `payload`.

Methods: `agent.hello`, `agent.registered`, `agent.heartbeat`, `task.request`, `task.cancel`, `task.response`, `stream.open`, `stream.chunk`, `stream.close`, `agent.update_offer`.

Reject unsupported major versions, malformed/oversized payloads, expired/replayed tasks and unsupported capabilities. Correlate all streams with request ID and sequence number.

Delivery: unique idempotent task IDs; duplicate delivery cannot repeat side effects. Persist long-running job state. Disconnect does not automatically cancel a task unless its contract says so. Apply backpressure; never create unbounded goroutines or queues.

## 6. Enrollment and identity

1. Authenticated owner creates a short-lived, single-use enrollment code scoped to tenant and selected capability profile.
2. Connector exchanges it once over TLS.
3. Control Plane atomically consumes it and issues a device identity and rotatable credential; store only a verifier/hash server-side.
4. Connector stores credential in root-owned config mode 0600 (or OS keychain on desktop); never print or log it.
5. Revocation blocks reconnect and task dispatch; rotation supports overlap and acknowledgement.
6. Enrollment cannot grant more than owner-selected capabilities and server policy.

Existing bearer-token enrollment/polling is a migration baseline, not proof that mTLS, SSH CA certificates or short-lived SSH certificates exist. Do not claim those features until designed and tested.

## 7. Authorization and execution

Every task is checked server-side for token/device validity, tenant ownership, device grants, capability, path roots, command restrictions, approval, expiry and rate limits. Connector independently validates authenticated session, protocol version, capability, expiry, size and local policy.

Default profile is read-only. Exec, filesystem writes, job mutation, tunnels and desktop control require separate grants; destructive actions require approval when configured.

Prefer typed operations over arbitrary shell fields. Execute commands as a dedicated unprivileged OS identity with explicit working directory, minimal environment, bounded stdin/stdout/stderr, timeout and process-group cancellation. No automatic sudo. Do not use a login shell unless explicitly required.

Never log raw commands, terminal keystrokes, file contents, secrets or environment values.

## 8. Capability registry

Initial:
- `metrics.read`: CPU, memory, disk, load, network.
- `filesystem.read`: bounded list/stat/read within configured roots.
- `filesystem.write`: write/rename/mkdir/delete with approval and backup semantics.
- `command.exec`: bounded one-shot commands under dedicated OS identity and policy.
- `jobs.manage`: durable bounded jobs, status, cancellation, retention and output caps.
- `terminal.pty`: interactive PTY streaming, separate grant and stricter idle/audit limits.

Later:
- `tunnel.forward`: local/SOCKS forwarding, loopback bind and destination policy.
- `database.read`: local peer/socket identity, read-only transactions, row/time limits.
- `desktop.stream`: optional isolated helper, not bundled by default.
- `web.internal_link`: reverse tunnel to approved private targets with SSRF protections.

Advertisement is descriptive, not authorization. Intersect advertised capabilities with owner grants and server policy for every task.

## 9. Jobs and monitoring

Collect timestamped metrics on configurable interval (default 60s); persist through Control Plane/PostgreSQL. Distinguish current, stale, missing and historical samples.

Jobs need restrictive state directory, durable metadata, bounded output, exit status and retention. Prefer supervised processes or systemd transient units; nohup alone is insufficient. Define crash recovery; never automatically replay non-idempotent commands.

## 10. Installation and updates

Publish versioned Linux amd64/arm64 artifacts, SHA-256 checksums and signed release metadata. Verify signature/checksum before install; reject downgrade except explicit recovery. Stage, validate, atomically switch, restart and health-check; retain last-known-good for rollback.

Initially require owner approval for updates; automatic updates are opt-in only after audit review. Installer validates OS/architecture, creates dedicated service user, installs hardened systemd unit and restrictive config. Use compatible hardening: `NoNewPrivileges`, `PrivateTmp`, `ProtectSystem`, `ProtectHome`, restricted writable paths, resource limits and syscall restrictions.

Installer must be inspectable and uninstallable. No hidden persistence or silent firewall changes.

## 11. Security and observability

TLS 1.3 where supported; certificate validation; per-device credential rotation/revocation; replay protection; bounded clock skew; strict schema/frame limits. Audit actor, device, capability, operation category, target reference, approval, time and outcome—never secrets or sensitive payload contents.

Canonicalize filesystem paths and defend against symlink escapes; application path restriction is not an OS sandbox. Internal links/tunnels require SSRF protections including DNS rebinding and IPv4/IPv6 special ranges.

Structured diagnostics: connection state, reconnect count, heartbeat latency, queue depth, task duration/outcome, resource use, update status and protocol failures. States: enrolling, connecting, online, degraded, updating, revoked, stopped. UI must show server-confirmed state and last-seen time.

## 12. Performance targets

Targets to measure on representative Linux systems, not release claims:
- Idle RSS under 50 MiB.
- Idle CPU under 1% averaged over five minutes.
- Record stripped binary size for both architectures.
- Reconnect automatically after network restoration.

Benchmark reports must include hardware, OS, Go version, flags, workload and duration.

## 13. Migration

Keep current HTTP polling/enrollment until WSS is implemented and verified. Add protocol negotiation and compatibility window. Migrate existing agents with explicit credential/protocol upgrade. Keep SSH-host and agent-device APIs distinct.

## 14. Acceptance criteria

1. No inbound listener; verify on test host with `ss -lntup`.
2. Enrollment is single-use, short-lived, tenant-bound and replay-resistant.
3. Revoked device cannot reconnect or receive tasks.
4. Network/DNS failures recover with bounded jittered backoff.
5. Heartbeats and multiplexing work under bounded concurrency.
6. Invalid, expired, replayed, oversized and unauthorized tasks fail closed.
7. Cancellation terminates process group and reports final state.
8. Path traversal and symlink escape tests fail closed.
9. Bad signature/checksum or interrupted update preserves last-known-good binary.
10. Linux amd64/arm64 builds/tests pass; attach measured resource report.
11. Existing polling agent and SSH host flows remain functional during migration.

## 15. Delivery phases

- C0 Discovery/threat model: map current enrollment, polling, task queue, DB schema and lifecycle.
- C1 Protocol core: typed envelope, validation, replay/idempotency, bounded concurrency.
- C2 WSS: authentication, heartbeat, reconnect, cancellation, stream framing.
- C3 Capability policy: grants, policy-version checks, typed handlers, audit.
- C4 Durability: jobs, recovery, metrics persistence.
- C5 Installer/service hardening.
- C6 Signed update channel and rollback.
- C7 Fuzzing, race tests, security and performance verification.

Each phase requires reviewed plan, RED/GREEN/REFACTOR tests, focused and full `go test ./...`, `go vet ./...`, and runtime verification.