# Implementation Plan: Privileged Operations Channel

**Spec:** docs/superpowers/specs/2026-12-03-privileged-operations-channel.md
**Target:** DEV only
**Release constraints:** no commit, push or Production deployment without separate approval.

## Stage 1 — Contract and threat model
- [x] Define canonical signed request envelope and Ed25519 signature/key-ID verification contract.
- [x] Define an initial typed operation registry; arbitrary shell/root PTY are excluded.
- [x] Define a fail-closed single-use nonce-store interface; durable PostgreSQL/device-side implementation remains Stage 2/3 work.
- [x] Add unit tests for signature tampering, expiry, stale policy, wrong device, replay, unknown operations, duplicate JSON keys and malformed typed arguments.
- [x] Require an approval-consumer interface that binds approval to user, device, actor, operation, canonical argument digest and policy version.

**Stage 2 progress note:** migrations 022, 023 and 024 are applied to the DEV database only. SQL nonce and privileged-approval adapters are implemented and unit-tested. The approval adapter consumes only rows explicitly populated with exact privileged operation, canonical argument digest, actor/token, device, owner and policy version fields. Existing legacy MCP approvals remain unbound and cannot satisfy privileged verification. Owner-scoped policy, approval-request and audit APIs are implemented. PostgreSQL integration tests remain unexecuted because `MOMKEN_TEST_DATABASE_URL` is not configured.

**Stage 1 implementation note:** the current package is a verified contract/library only. It does not execute privileged operations, persist nonces, consume production approvals, install a helper, or grant OS privileges. Those integrations must be implemented and tested before this channel can be enabled.

## Stage 2 — Backend policy and audit
- [x] Add ordered PostgreSQL migration for durable per-device privileged request nonces (`022_privileged_operations.sql`).
- [x] Implement SQL-backed atomic nonce consumption with a unique device/nonce key and fail-closed database errors.
- [x] Add unit tests for atomic conflict handling and unavailable database behavior.
- [x] Apply migrations 022-024 to DEV through `deploy/scripts/db-migrate.sh` and verify schema; Production untouched.
- [x] Add owner-scoped capability status, enable/disable, policy and audit APIs (DEV code; migration 024 authored, not applied).
- [x] Add a SQL approval consumer bound to exact operation digest, device, actor/token and policy version; preserve legacy MCP approval semantics.
- [x] Add a privileged-approval creation path that populates the exact binding fields and remains pending until explicit owner decision.
- [x] Add authorization and cross-owner PostgreSQL integration tests (authored; execution requires MOMKEN_TEST_DATABASE_URL).


**Stage 2 implementation update (2026-12-03):** Added owner-session-only device policy GET/PUT endpoints, a privileged approval request endpoint bound to an active owner token, device, mutating operation, canonical argument SHA-256 and current policy version, plus a per-device privileged audit read endpoint. Policy updates and approval creation write audit events transactionally. Privileged approvals are created as `pending`; the existing owner approval decision endpoint remains the only path to `approved`. Migrations 022-024 were applied to the DEV database using the repository migration runner; schema objects and migration ledger were verified. The DEV API user service was restarted and returned healthy. PostgreSQL integration tests remain unexecuted because `MOMKEN_TEST_DATABASE_URL` is not configured.

## Stage 3 — Root helper
- [x] Implement helper as a separate Go command/package with no shell execution (DEV source only; not installed).
- [x] Verify signed envelopes against pinned public keys and exact local device/user/actor/policy identity.
- [x] Add durable single-use nonce and approval-ID storage plus bounded system command execution.
- [x] Implement initial allowlisted read-only, service restart and atomic agent config operations.
- [ ] Package a signed installer/uninstaller with safe file ownership and permissions.
- [ ] Test privileged operations as root in an isolated fixture; unprivileged invocation is verified to fail closed.


**Stage 3 implementation update (2026-12-03):** Added `internal/privileged/helper` and the standalone `cmd/privileged-helper` entry point. It accepts one bounded signed envelope on stdin; there is no listener, shell, free-form command, dynamic systemd unit, or request-selected filesystem path. It pins an Ed25519 public key and exact user/device/device-key/actor/policy version, checks local enablement/allowlists, verifies expiry/signature, persists one-use nonces and approval IDs in a root-private state directory, and performs only fixed `systemctl` operations. Agent config updates are limited to `server_url`/`api_url` and use a same-directory atomic replacement before restarting the fixed agent unit. Root execution, root-owned mode-0600 helper config, root-managed directory chains, and safe agent-config path checks are enforced by the CLI. Unit tests, concurrent replay tests and race detection pass. The command was invoked as the unprivileged DEV SSH account and correctly refused to run. No helper binary was installed, no sudoers rule/systemd unit was created, and no privileged operation was executed.

**Critical integration boundary:** the helper trusts a signature from its pinned control-plane key as an attestation that the control plane already consumed the exact owner approval. The helper also consumes that approval ID locally once. The API signing path is now implemented in source: an owner-session endpoint locks and revalidates the exact approved SQL row, verifies actor scope/device restrictions/current policy/canonical argument digest, creates a 90-second Ed25519 envelope, consumes the approval and audits issuance transactionally. The API returns the stable opaque `device_key_id` and signing public key in the owner-scoped policy response when signing is configured. Migration 026 was applied to DEV. **No private signing key has been generated or configured**, so the endpoint deliberately remains unavailable (503) until secure DEV key provisioning. `device_key_id` is an opaque stable binding, not a cryptographic device public key; device key enrollment/proof-of-possession and key rotation remain outstanding. PostgreSQL integration tests were authored but not executed because `MOMKEN_TEST_DATABASE_URL` is unset. Do not enable or install the helper until key provisioning, enrollment/rotation, transport, and root-only isolated execution are complete.


**Stage 3/Control Plane signing update (2026-12-03):** Added `privileged.Signer` with strict Ed25519 key loading, 90-second TTL, random request/nonce IDs, mutating-operation-only issuance, and tests. Added `POST /api/v1/hosts/{id}/privileged-approvals/{approvalID}/envelope`; it consumes only an explicitly approved, unexpired, exact-binding approval after checking current policy, token revocation/scopes/device restriction, and canonical argument digest. The transaction marks the approval consumed and records `privileged.envelope.issued` before returning the signed envelope. Migration `026_privileged_signing_identity.sql` adds a stable opaque per-device identity and was applied to DEV. Signing is configured in DEV: the API process has the signing settings and the private-key file is API-account-owned with mode 0600. The key remains on the API host and is not copied to the root helper.

## Stage 4 — Transport adapters
- [ ] Add privileged capability discovery to Agent and SSH device capabilities.
- [ ] Route through Agent when capable; otherwise use verified SSH helper.
- [ ] Preserve approval, host-key, owner, scope and audit enforcement.
- [ ] Add uncertain-outcome behavior; never blindly replay writes.

## Stage 5 — UI and MCP
- [ ] Show the channel within the existing device detail view.
- [ ] Add status, enable/disable, allowlisted operations, approvals and audit.
- [ ] Add MCP tools with explicit privileged scope and operation schema.
- [ ] Verify Arabic RTL, English LTR, mobile, desktop and keyboard interaction.

## Stage 6 — DEV verification
- [ ] Go unit and integration tests.
- [ ] Frontend tests, lint and TypeScript checks.
- [ ] Security negative tests and git diff --check.
- [ ] DEV-only end-to-end check using a dedicated non-production test device.
- [ ] Confirm no Production device/service/config was accessed or changed.

**Transport architecture decision (2026-12-12):** Keep the outbound Agent unprivileged and retain `no_new_privileges`. Its privileged path must use a root-owned local Unix-socket broker with peer credential verification and signed-envelope-only framing. The existing one-shot stdin helper is not an Agent transport. The API envelope issuance path must be connected to an owner-authorized Agent task delivery path; no broad sudo or root shell is permitted.

**DEV verification (2026-12-12):** The authorized `@MKTerminal` SSH channel verified root access on the DEV host. The complete Go API suite and `go vet ./...` passed as the normal service user; helper package race tests passed. The DEV API signer is configured with a private key file owned by the API account and mode 0600. No helper config, root broker, socket, systemd unit, sudoers rule, or binary was installed, and no Production resource was accessed.

## Broker implementation checkpoint (2026-12-12)

Implemented in source (not installed): `internal/privileged/helper.ServeUnix` and the `cmd/privileged-broker` entry point. The broker requires root, an exact non-root Agent UID, a root-owned non-group/world-writable socket parent, and a configured socket group. It creates a root-owned `0660` Unix socket, checks each peer using `SO_PEERCRED`, uses one bounded length-prefixed envelope per connection, caps concurrency and I/O deadlines, and routes requests through `helper.Execute`. It has no TCP listener or command-string interface. Tests cover peer rejection and signed framed request processing.

Still outstanding: Agent socket client and task type, API envelope-to-Agent task delivery, device key proof-of-possession/enrollment and policy refresh, service packaging/installation, and DEV end-to-end tests with the actual Agent identity. Do not enable the broker until these controls pass.
