# Privileged Operations Channel

**Date:** 2026-12-03
**Status:** Proposed for implementation in DEV
**Scope:** Momken Terminal API, outbound Agent, SSH fallback, device UI and MCP

## 1. Goal

Provide a controlled administrative execution path for device maintenance when the normal SSH account is non-root, without asking the owner to run manual commands, sharing a root password, or granting unrestricted passwordless sudo.

This is a capability attached to the existing Device identity. It is not a second device and does not replace Agent or SSH.

## 2. Channel model

A Device may expose three independently reported channels/capability paths:

- **Agent:** preferred when enrolled and online. Existing Agent installations may run with elevated OS privileges; report the actual service identity and capabilities rather than assuming.
- **SSH:** authenticated interactive and non-interactive access under the configured SSH account.
- **Privileged Operations:** a narrowly-scoped root helper available over a verified SSH session. It is not a general root shell and does not make the SSH login itself privileged.

The UI must show Privileged Operations as Available, Not installed, Needs approval, or Unavailable, with the reason and last verification time.

## 3. Remote helper design

Install a small, root-owned helper (momken-terminal-privd or equivalent) with:

- executable owned by root, not writable by the SSH user;
- dedicated configuration and signing key readable only by root;
- Unix socket under /run/momken-terminal/ with restrictive ownership/mode if using a resident broker;
- no TCP listener and no shell/eval execution;
- a fixed operation registry with typed arguments and strict validation;
- bounded execution time, output size, concurrency and rate;
- structured JSON request/response, no free-form command field.

Prefer a root-owned helper/broker over broad sudo NOPASSWD: ALL. If sudo is the transport, sudoers may authorize only the exact fixed helper executable with no wildcard command arguments. The helper itself must enforce the operation schema and authorization envelope.

### 3.1 Outbound Agent transport constraint

The outbound Agent may run under Linux `no_new_privileges`. Do not solve privileged execution by adding `sudo`, setuid wrappers, or changing this service hardening. Use a root-owned local Unix-socket broker that accepts only signed envelopes:

- No TCP listener; one bounded envelope and one structured response per connection.
- Restrictive socket ownership/mode plus Linux `SO_PEERCRED` verification against the exact non-root Agent UID.
- Reuse the signed-envelope helper verifier and fixed operation registry; never accept a shell command, executable, or request-selected path.
- Bound concurrency, frame sizes and I/O deadlines; fail closed on malformed or unauthorized peers.
- Agent forwards opaque envelopes only and never holds the control-plane private signing key.


## 4. Authorization envelope

Every privileged request must be signed by the control plane and bound to:

- user/account ID;
- device ID and device public identity;
- MCP token or web actor identity;
- operation name and canonical argument digest;
- approval ID and policy version;
- issued-at, expiry (short TTL), unique nonce and request ID.

The helper verifies signature, target identity, expiry, allowed operation and payload digest. Nonces are single-use and persisted safely to prevent replay. Reject unknown fields, malformed JSON, duplicate keys, oversized payloads, expired requests and mismatched device/operation/payload.

No authorization decision may be inferred from SSH login alone.

## 5. Policy and approvals

- Default state is disabled until explicitly installed and enabled by the device owner.
- Default privileged policy is deny.
- Read-only diagnostics may be enabled separately from changes.
- Every state-changing privileged operation requires a single-use owner approval by default.
- Approval binds to exact device, operation, arguments, actor/token, policy version and expiry.
- Changing arguments, target, device, actor or policy invalidates the approval.
- Approval is never reusable and cannot be replayed through another channel.
- Emergency disable/revoke must be available from the device page and API.

Reuse the existing MCP approval lifecycle where possible, but add a distinct privileged-operation identity and audit event; do not weaken current approval checks.

## 6. Initial operation catalog

Phase 1 should be deliberately small:

Read-only:
- inspect helper installation and version;
- inspect effective service state and selected non-secret unit metadata;
- validate a configured Agent API origin and TLS certificate.

State-changing (approval required):
- restart one explicitly selected allowlisted systemd unit;
- update one allowlisted Agent configuration field using an atomic write, strict schema validation, root ownership/mode preservation and timestamped backup;
- restart the Agent after a validated configuration change.

Do not expose arbitrary systemctl, package managers, arbitrary file writes, arbitrary sudo, arbitrary shell commands, or a root PTY through this channel.

## 7. Transport and fallback

- Prefer Agent for an operation only when it advertises the required capability and is online.
- Otherwise use verified SSH plus the installed privileged helper.
- Never bypass SSH host-key pinning.
- Both transports must enforce the same owner, scope, policy, approval, target and audit checks.
- A transport failure must not silently retry a non-idempotent privileged operation. Return an outcome_unknown state when execution may have started.
- Do not duplicate a Device record; all channels attach to the existing device ID.

## 8. Audit and observability

Record actor, token, device, operation, transport, approval ID, policy version, request ID, start/end time, duration, outcome and bounded safe metadata. Never record signing keys, authorization envelopes, passwords, private keys, raw secrets or arbitrary file contents.

Expose helper version, capability status, last heartbeat/verification, failure reason and revocation state. Avoid claiming availability based only on successful SSH login.

## 9. Security requirements

- Fail closed on missing helper, invalid signature, clock skew, invalid device identity, stale policy, replay, unknown operation or unavailable approval service.
- Use cryptographic signature verification with a pinned control-plane public key; do not distribute a shared signing secret to devices.
- Rotate signing keys with key IDs and overlap support.
- Protect nonce persistence against rollback; if replay state is unavailable, reject privileged requests.
- Limit helper system calls and use absolute executable paths with fixed argument construction.
- Never interpolate user input into a shell command.
- Protect helper installation and updates with checksum/signature verification and atomic replacement.
- Provide a complete uninstall/revoke path that removes helper authorization without deleting the Device or SSH channel.

## 10. Delivery phases

1. Design and contract: operation schema, signature format, replay storage, helper lifecycle and threat model.
2. Backend: capability model, policy endpoints, privileged request/approval binding, audit and typed outcomes.
3. Helper: root-owned installer/helper, signature verification, nonce protection and allowlisted operations.
4. Agent/SSH adapters: capability-aware execution with no unsafe replay.
5. UI/MCP: per-device channel status, enable/disable, operation catalog, approval prompts and audit history.
6. Verification: unit, integration, security negative tests, helper sandbox tests and DEV-only real-device smoke tests.

## 11. Acceptance criteria

- No arbitrary root shell or unrestricted sudo path exists.
- No privileged request executes without a valid signed envelope and required owner approval.
- A request cannot be replayed, altered, moved to another device or consumed by another actor/token.
- SSH host-key verification and device ownership remain mandatory.
- The channel is represented under the existing Device identity.
- Agent and SSH paths enforce equivalent policy and audit requirements.
- Revocation disables the helper immediately or within a documented bounded interval.
- Existing non-privileged SSH, Agent and MCP operations remain compatible.
- All changes are developed and tested on DEV only; no Production host, service, config or deployment is touched.
