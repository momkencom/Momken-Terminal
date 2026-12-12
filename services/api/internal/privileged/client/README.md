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

The Agent recognizes the `privileged_operation` task kind and forwards its
`payload.envelope` bytes to this package. Configure the Agent JSON file with
`privileged_broker_socket` set to the absolute local socket path. The API does
not yet enqueue this task kind: approval-bound task issuance, device
proof-of-possession, policy refresh, broker installation/health reporting,
and end-to-end tests remain required before enabling the broker on a device.

Example Agent configuration fragment (do not create the socket or enable a
broker service until the remaining enrollment and integration controls pass):

```json
{
  "privileged_broker_socket": "/run/momken-terminal/privileged.sock"
}
```
