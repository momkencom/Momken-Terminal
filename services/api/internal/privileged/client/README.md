# Privileged broker client

This package is the unprivileged Agent-side transport for a signed privileged
request. It sends one opaque envelope over a local Unix socket using the same
4-byte big-endian length-prefixed framing as `internal/privileged/helper`.

Security properties:

- It does not sign requests, hold API signing keys, construct commands, or run
  privileged operations itself.
- The root broker independently checks the connecting process UID with
  `SO_PEERCRED`, then delegates envelope verification and execution to the
  existing helper policy.
- The client bounds envelope and response sizes, uses context-aware dialing and
  I/O deadlines, and rejects malformed or trailing response JSON.
- A successful transport response is not evidence that an operation was
  approved; the broker's signed-envelope verifier remains authoritative.

The package is intentionally not wired into Agent task polling yet. API-side
approval-bound task issuance, device proof-of-possession, policy refresh, Agent
configuration/packaging, and end-to-end tests must be completed before the
broker can be installed or enabled on a device.
