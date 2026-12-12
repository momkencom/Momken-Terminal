# Momken privileged helper (development implementation)

This command is intentionally a narrow root-owned one-shot executor, not a shell.
It reads one signed JSON envelope from stdin, verifies the pinned Ed25519 control-plane
key, device/user/device-key/actor identity, policy version, expiry, operation schema,
nonce and one-use approval identifier, then performs only a fixed operation.

Supported operations:

- `agent.status.inspect`: fixed `systemctl show` for `momken-terminal-agent.service`.
- `agent.origin.validate`: validate an HTTPS origin without executing a command.
- `systemd.unit.restart`: fixed `systemctl restart` for the single allowlisted agent unit.
- `agent.config.update`: atomically update only `server_url` or `api_url` in the configured
  agent JSON file, then restart the same fixed agent unit.

There is no shell, command argument passthrough, network client, dynamic unit
name, or arbitrary file path in the request. For persistent local Agent transport, use
`cmd/privileged-broker`; it exposes this same executor over a peer-credential-checked
Unix socket with bounded length-prefixed framing. The one-shot command itself does not
open a listener. The helper config pins all identities, key,
policy version, allowed mutating operations, agent config path and replay-state directory.
The config must be root-owned with mode 0600. Its parent directories and the replay-state
path must be root-owned and not writable by group/other. The agent config parent chain must
also be root-managed so a non-root account cannot race a symlink or path replacement.

The envelope signature is an attestation by the pinned control-plane key. The control
plane MUST verify and consume the exact owner approval (owner, device, actor/token,
operation, canonical argument digest and policy version) before signing an envelope.
The local helper additionally consumes the approval ID and request nonce durably. The
helper does not independently connect to the control-plane database and cannot turn a
pending approval into an approved one.

This is implementation code only. No binary has been installed, no sudoers rule or
systemd unit has been created, and no production host has been touched. The installer,
key provisioning/rotation, policy refresh protocol, Agent-side socket client, owner-approved task delivery, device proof-of-possession, and isolated root-helper execution test remain outstanding. Do not enable this helper until
those controls and the DEV-only end-to-end tests are complete.

## Control-plane envelope issuance (DEV source)

The API exposes `POST /api/v1/hosts/{hostID}/privileged-approvals/{approvalID}/envelope`
for the owning web session. It locks the approval row, rechecks that it is explicitly
approved and unexpired, revalidates the current device policy and actor token scopes,
checks the canonical argument digest, signs a 90-second envelope, marks the approval
consumed, and writes an issuance audit event in one database transaction. Repeated
issuance attempts conflict. `GET /api/v1/hosts/{hostID}/privileged-policy` exposes the
opaque per-policy `device_key_id` and (when configured) the signing key ID/public key.

The DEV API is configured with `PRIVILEGED_SIGNING_KEY_ID` and
`PRIVILEGED_SIGNING_PRIVATE_KEY_FILE` (absolute path to a base64-encoded 64-byte Ed25519
private key in a regular file owned by the API account with mode 0600). The loader opens
with no-follow semantics and rejects symlinks, wrong ownership, broad permissions and
oversized files. If either setting is missing or invalid, signing remains unavailable and
the endpoint fails closed with 503. No signing private key has been generated or installed
in the DEV environment yet.
The `device_key_id` is an opaque stable identity binding, not a device public key or proof
of possession; a separate device-key enrollment/rotation protocol remains outstanding.
