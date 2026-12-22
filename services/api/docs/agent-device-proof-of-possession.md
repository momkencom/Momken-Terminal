# Agent device proof-of-possession

## Status

Design proposal for the next Agent security increment. This document does not enable privileged execution, change Agent privileges, or alter production devices.

## Current boundary

Agent enrollment currently exchanges a short-lived, single-use enrollment code for a bearer device token. The API stores only the token hash and authenticates Agent requests with that bearer token. Privileged request envelopes are separately signed by the API's Ed25519 signing identity and checked by the local broker. The `device_key_id` in the privileged policy is an opaque device-binding identifier, not proof that the Agent possesses a private key.

Consequently, theft of an Agent bearer token is sufficient to impersonate that Agent at the HTTP API until the token is revoked. TLS protects transport but does not provide proof of possession after a token is copied.

## Goal

Require every Agent API request to prove possession of a device-specific Ed25519 private key, while retaining the bearer token as an additional credential and preserving the existing API-signed privileged envelope / local broker trust boundary.

The private key is generated and retained on the Agent host. The API stores only the public key. The private key must never be uploaded, logged, or included in a privileged envelope.

## Enrollment protocol

1. The authenticated owner creates an enrollment for an existing SSH host. The API issues the existing high-entropy, one-time code with its existing short expiry.
2. The Agent validates the server URL using the existing HTTPS-only rule, generates an Ed25519 keypair locally, and persists the private key in a dedicated file with owner-only permissions. The file must be created atomically with exclusive creation; reject symlinks, non-regular files, unexpected ownership, and permissions broader than 0600. Do not overwrite an existing identity silently.
3. The Agent submits the enrollment code, version, and raw Ed25519 public key. The API validates the key length and binds it to the host referenced by the enrollment row inside the same transaction that consumes the one-time code and issues the device token.
4. The API returns the device ID and bearer token once. The Agent stores the token separately from the private key. A failed config write must not print or persist the token in logs.
5. Re-enrollment or key rotation requires a fresh owner-authorized enrollment code. It atomically replaces the previous public key and token hash and records an audit event. Revocation clears both credentials.

The one-time enrollment code remains an authorization secret: possession of the code authorizes enrollment. Proof-of-possession binds the resulting identity to the generated private key; it does not make a stolen enrollment code harmless.

## Signed Agent request format

All authenticated Agent HTTP requests (polling, task status, results, terminal lifecycle, terminal I/O) carry:

- `X-Momken-Agent-Key-Id`: stable, non-secret key identifier derived from the public key fingerprint.
- `X-Momken-Agent-Timestamp`: Unix seconds.
- `X-Momken-Agent-Nonce`: fresh cryptographically random value (at least 128 bits).
- `X-Momken-Agent-Signature`: base64url Ed25519 signature.

The signed message is a versioned, unambiguous canonical byte sequence containing:

```text
protocol-version
HTTP method
escaped request path and canonical query
SHA-256 of the exact request body (empty-body hash for GET)
device ID
key ID
timestamp
nonce
```

Use length-prefix encoding or another single, formally specified canonical encoding; do not sign ad-hoc concatenated strings with ambiguous delimiters. The bearer token remains in the Authorization header and is not included in the signed message.

The API first validates the bearer token and obtains the host ID, then loads the active public key for that host and verifies the signature over the exact request method, URI, body bytes, and headers. It rejects unknown key IDs, malformed signatures, timestamp skew outside a small documented window, and invalid request bodies before dispatching the handler.

## Replay protection and transaction ordering

- Enforce a unique database constraint on (host_id, nonce) for accepted signed requests.
- Insert the nonce only after cryptographic verification, in the same transaction as the operation's state transition where practical.
- A duplicate nonce is rejected. Expired nonce rows may be pruned by a bounded cleanup job; uniqueness must not depend on cleanup timing within the accepted timestamp window.
- Never fall back to bearer-only authentication when proof headers are absent or invalid.
- Keep response errors generic; do not disclose whether a key ID, nonce, or signature was the failing component.

## Rotation and revocation

- Rotation is authorized by a fresh owner-issued enrollment code, not by a caller-supplied public key on an ordinary authenticated endpoint.
- Rotation atomically updates the public key, key ID, and token hash; outstanding requests signed by the old key fail immediately after commit.
- Agent revocation clears the token hash and active public key and invalidates pending tasks according to the existing cancellation policy.
- Audit only host ID, key fingerprint, and action metadata. Never log tokens, private keys, signatures, or request bodies.

## Compatibility and rollout

This is a protocol-versioned security change. Do not silently accept unsigned requests for legacy Agents. Before enforcement, ship an Agent/API pair that supports signed requests and a deliberate owner-controlled re-enrollment/upgrade path. If mixed-version operation is required, gate it behind an explicit per-host policy with a removal date; never let privileged operations use the compatibility path.

## Required tests

### Cryptographic unit tests
- Valid signature accepted for exact method/path/query/body/device/key tuple.
- Reject modified method, path, query, body, device ID, key ID, timestamp, nonce, or signature.
- Reject malformed/incorrect-length public keys and signatures.
- Reject timestamps outside the allowed skew.
- Verify canonicalization is stable and unambiguous for escaped paths, repeated query keys, empty bodies, and Unicode.

### API and database tests
- Enrollment binds the submitted public key only to the host in the locked, unconsumed enrollment row.
- Invalid key, expired code, consumed code, host mismatch, and concurrent enrollment are rejected.
- Bearer token without proof headers is rejected after enforcement.
- Wrong key, wrong device, stale timestamp, duplicate nonce, and altered body are rejected.
- Concurrent replay attempts result in exactly one accepted request.
- Rotation invalidates the old key and token atomically; revocation invalidates both.
- Every Agent endpoint requires the same authentication middleware; no terminal or task endpoint is accidentally left bearer-only.

### Integration and operational checks
- Linux and macOS Agent builds persist the private key safely and sign all Agent API requests.
- Config migration never overwrites an existing key and provides a clear re-enrollment error.
- API logs, audit events, crash output, and CI artifacts contain no private key or bearer token.
- DEV end-to-end test covers enrollment, polling, cancellation, terminal I/O, results, rotation, and revocation.
- Privileged Broker remains disabled until owner approval, signed envelope validation, device proof-of-possession, replay protection, and DEV end-to-end checks all pass.

## Implementation sequence

1. Add a small `agentproof` protocol package with canonical message encoding, Ed25519 signing/verification, timestamp validation, and unit tests.
2. Add database storage for the active Agent public key and replay nonces, with indexes and bounded cleanup.
3. Extend enrollment to accept and bind the public key transactionally; add rotation/revocation audit coverage.
4. Update the Agent to generate and securely persist its keypair and sign every authenticated request.
5. Add API middleware that verifies the signature and consumes the nonce for every Agent route.
6. Add PostgreSQL integration tests, mixed-version rollout policy, and DEV end-to-end validation.
7. Only after those gates, connect privileged task issuance to the existing allowlisted, owner-approved Broker envelope flow.

## Non-goals

- No root Agent, unrestricted sudo, generic privileged shell, or widening of the Broker allowlist.
- No server-side storage of Agent private keys.
- No bearer-only fallback for privileged operations.
- No deployment or activation on real devices as part of this design increment.
