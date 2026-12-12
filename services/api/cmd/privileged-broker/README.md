# Momken privileged broker

`momken-privileged-broker` is the local Unix-socket transport for the signed
privileged helper. It must run as root and accepts connections only from the
single configured, non-root Agent UID, checked with Linux `SO_PEERCRED` on every
connection. The socket is created root-owned with mode `0660` and the configured
Agent group. The socket parent must already exist, be a real directory, be
root-owned, and not be writable by group or other.

Each connection carries exactly one four-byte big-endian length-prefixed JSON
request envelope (maximum `privileged.MaxEnvelopeBytes`) and receives one
length-prefixed JSON response. The broker has bounded concurrency, a fixed I/O
deadline, bounded response size, and no TCP listener. It accepts no shell
command, executable, unit name outside the helper allowlist, or file path from
the client. All requests pass through `helper.Execute`, including signature,
identity, policy, expiry, nonce, and approval verification.

## Example invocation

Provision the Agent UID and its primary/authorized socket GID from the host's
actual service account; do not copy example numeric IDs blindly:

```sh
/usr/local/sbin/momken-privileged-broker \
  --config /etc/momken-terminal/privileged-helper.json \
  --socket /run/momken-terminal/privileged.sock \
  --agent-uid <agent-uid> \
  --socket-gid <agent-group-id>
```

The config must be provisioned independently as a root-owned `0600` file and
contains only the pinned public key and the exact user/device/actor/policy
identity, operation allowlist, Agent config path, and root-owned replay-state
path. The control-plane private signing key must never be copied to this host.

This command is not yet installed or enabled on DEV. Agent-side framed socket
client, end-to-end task delivery from an owner-approved API envelope, identity
proof-of-possession/enrollment, service packaging, and a full negative-test
matrix remain prerequisites. Do not enable the broker until those pieces are
implemented and verified together.
