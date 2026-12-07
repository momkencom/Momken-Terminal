# Momken Terminal — Individual Hybrid Workspace Design

**Date:** 2026-12-02
**Status:** Approved for phased implementation in DEV
**Repository:** /home/barakanid/momken_projects/momken-terminal

## 1. Product boundary

Momken Terminal is a personal infrastructure workspace. Every account belongs to one individual. Each user's devices, credentials, operations, policies, approvals, settings, and audit history are private to that user.

Explicit exclusions:
- Organizations, teams, memberships, invitations, role hierarchies, and shared devices.
- User-facing Platform Admin, Organization Admin, Operator, or Viewer roles.
- Google and GitHub sign-in in the first delivery.
- Production rollout without separate explicit approval.

See ADRs:
- docs/adr/0001-individual-user-ownership.md
- docs/adr/0002-hybrid-device-identity.md

## 2. Core domain

- User: the individual account owner.
- Device: one remote computer, represented once in inventory.
- Channels: Agent and SSH paths attached to the same Device.
- Capability: an operation supported by a particular channel.
- MCP Tool: stable public operation, independent of transport.
- Policy and Approval: owner-controlled authorization for a Device, tool, capability, and operation.
- Operation: synchronous or durable asynchronous work with status and cancellation semantics.
- Audit Event: protected record of decisions and outcomes without secrets or sensitive command/file contents.

The glossary is maintained in CONTEXT.md.

## 3. Device and execution model

1. Agent is the preferred channel.
2. Select the channel per requested capability, not only by a global online flag.
3. Fall back to SSH when Agent is offline or lacks the requested capability and SSH supports it.
4. Keep one Device identity, owner, policy, and audit history across channels.
5. Return normalized results and typed errors, including selected channel and fallback reason.
6. Discover OS, installed tools, permissions, and channel capabilities when connected; refresh when the environment changes.
7. Support synchronous calls for short work and durable asynchronous operations for long work.
8. Bound concurrency and serialize conflicting operations.
9. Reconnect may restore observation of durable operations, but must never replay an uncertain write or command.

## 4. MCP and API contracts

- Preserve existing MCP tool names and compatible schemas unless a versioned change is necessary.
- Route every tool through a shared authorization and execution boundary.
- Use Agent/SSH adapters behind a channel-neutral operation interface.
- Expose REST APIs documented with OpenAPI 3.1, alongside MCP.
- Support owner-created, least-privilege API credentials with expiry and revocation.
- Every route, tool, and background job enforces user_id ownership server-side.

## 5. Security and policy

- Fine-grained policy is scoped to the individual user and their Device/tool/operation.
- Read-only is the safe baseline for delegated MCP credentials.
- Writes and command execution are gated by explicit policy and, when required, owner approval.
- Approval is single-use, time-limited, and bound to actor, Device, tool, exact payload digest, and expiry.
- Secrets are encrypted at rest, never exposed to browser code or MCP results, and redacted from logs.
- Command execution has bounded duration, output, and resources, with default-deny restrictions where appropriate.
- Audit events capture actor, Device, tool, channel, policy/approval decision, outcome, duration, and safe metadata.
- Audit records cannot be modified through ordinary application interfaces.

## 6. Identity and onboarding

- Email and password authentication for the first delivery.
- Registration defaults to open and supports open, invite_only (shared invitation code), or closed modes through environment configuration; unknown modes fail closed.
- SMTP settings are environment-configurable and require STARTTLS; account owners can inspect non-secret settings and send a test email to their own address.
- Google/GitHub sign-in is deferred.
- No phone-number requirement.
- Preserve strict personal ownership and cross-user isolation.

## 7. User experience

- Responsive Arabic and English interface with complete RTL/LTR behavior.
- Overview shows owned Devices, channel health, recent operations, and meaningful empty/loading/error states.
- Device details show both channel statuses, discovered capabilities, policy, health, and events.
- MCP workbench supports tool discovery/testing, inputs, outputs, structured errors, duration, selected channel, and fallback reason.
- Operations, approvals, audit history, and settings have focused pages.
- Advanced diagnostics remain available without overwhelming the default workspace.

## 8. Reliability, observability, and retention

- Automatic reconnect and bounded backoff for Agent and SSH.
- Explicit offline state when both channels are unavailable.
- Durable operation state where recovery is safe; no automatic replay of uncertain writes.
- Per-user/device concurrency limits and conflict ordering.
- Monitor service health, channel availability, latency, resource use, and repeated failures.
- In-app and email notifications for important events; owner controls notification preferences.
- Retention is configurable by data class, with scheduled cleanup and documented audit/security exceptions.

## 9. Delivery constraints

- Evolve existing Next.js, Go, and PostgreSQL architecture; no rewrite absent evidence of a blocker.
- Use ordered PostgreSQL migrations; do not introduce SQLite.
- Preserve SSH, SFTP, vault, tunnels, OAuth/MCP compatibility, and Agent enrollment behavior.
- Develop and test only in DEV. Do not change Production services, domains, data, or deployment.
- Preserve pre-existing uncommitted user changes. No commit or push unless separately requested.

## 10. Acceptance gates

### Ownership
- Cross-user access is denied for devices, credentials, operations, approvals, settings, and audit events.
- No organization/team/role/sharing UI or API is introduced.

### Hybrid execution
- One Device appears once even when both channels are available.
- Agent is selected when online and capable.
- SSH is selected when Agent is unavailable/incapable and SSH can safely perform the operation.
- No fallback bypasses policy, approval, host-key verification, or command/path restrictions.
- Both-channel outage returns a clear unavailable state.
- Reconnect never duplicates an uncertain write or command.

### MCP and operations
- Existing MCP tool contracts remain compatible.
- Every tool has owner, scope, policy, approval, and audit coverage.
- Long operations expose status and safe cancellation.
- Outputs and errors are normalized without leaking secrets.

### Product and operations
- Registration mode and SMTP are configurable.
- OpenAPI 3.1 describes the REST surface.
- UI supports Arabic RTL, English LTR, mobile and desktop.
- Retention cleanup and notifications are tested.
- Go tests, frontend tests, lint, build, API integration tests, and real DEV Agent/SSH smoke tests pass.

## 11. Delivery order

1. Discovery and gap matrix against current code.
2. Ownership/authentication/configuration gaps.
3. Unified capability-aware execution and operation lifecycle.
4. Policy, approvals, secrets, and audit hardening.
5. Device and MCP workbench UX.
6. OpenAPI, notifications, retention, and monitoring.
7. End-to-end DEV verification and release-readiness report.
