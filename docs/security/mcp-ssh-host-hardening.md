# SSH host hardening for MCP agents

## Security boundary

MCP token scopes, host restrictions, path allowlists, command allowlists, approval binding, and audit records are application-level controls. They are not an operating-system sandbox. In particular, SFTP path validation currently resolves symlinks before the file operation, but validation and the subsequent file operation used separate SFTP sessions. Restricted MCP file operations now validate and perform the operation through the same SFTP session, reducing that cross-session race. SFTP does not expose a portable descriptor-relative `openat` operation, so a hostile process that can concurrently replace symlinks may still race path resolution (TOCTOU).

Treat the SSH account's OS permissions as the final access boundary. Do not grant the account broader filesystem or command access than the token is intended to exercise.

## Recommended account model

1. Create a dedicated, non-root Unix account for each trust boundary (for example, one account per customer or environment). Do not reuse a personal administrator account.
2. Make allowed project roots owned by that account or by a dedicated group. Grant only the minimum read/write/execute bits required; ensure parent directories cannot be renamed or replaced by untrusted users.
3. Keep secrets, system configuration, SSH private keys, backups, and unrelated tenant data outside the account's accessible roots. Verify permissions on every ancestor directory, not only the leaf directory.
4. Use separate SSH identities/accounts for file-only access and command execution when possible. File-only accounts can use `internal-sftp` and a chroot; command execution accounts cannot be treated as SFTP-only.
5. If both SFTP and command execution are required, prefer a dedicated container or similarly isolated execution environment with a narrow bind-mounted workspace, resource limits, no host credentials, and an explicit network policy. The container boundary must be configured by the host operator.
6. Disable TCP forwarding, agent forwarding, X11 forwarding, and unnecessary TTY allocation for the agent account where compatible with the host's operational requirements. Do not disable the shell or force `internal-sftp` on an account that must run approved commands.
7. Restrict executable commands at the OS/container layer as well as in the token policy. An application allowlist is not a replacement for a restricted runtime, especially when a permitted interpreter can launch arbitrary child processes.
8. Keep SSH host-key pinning enabled. Rotate credentials deliberately and review account/group membership and authorized keys.

## Chroot and execution compatibility

`ChrootDirectory` plus `ForceCommand internal-sftp` is appropriate for a file-transfer-only identity. It is generally incompatible with this product's `run_command` tool because that tool needs an SSH command session. Do not apply both settings to the same account and expect command execution to continue working.

For combined file and command access, use a container or a dedicated restricted account with OS permissions as the boundary. A chroot alone is not a complete command sandbox; binaries, libraries, devices, mounts, and network access inside it must also be controlled.

## Operator verification checklist

Before enabling write or execution scopes on a host, the host owner should verify:

- The SSH username is non-root and dedicated to this integration.
- The account cannot read unrelated users' home directories, application secrets, or host configuration.
- Symlink creation/replacement is limited to trusted principals within allowed roots.
- Parent directories of allowed roots are not writable by untrusted principals.
- The account cannot escape the intended container/workspace through mounts, devices, privileged capabilities, or exposed host sockets.
- Network egress and child-process execution are limited to what the workload needs.
- A negative test confirms the account cannot read or write a known file outside its workspace, and cannot execute a prohibited command.

Do not change sshd configuration, create or modify system users, alter firewall rules, or restart SSH services as part of application setup without explicit host-owner approval. Test changes on a disposable host/container first and preserve an out-of-band recovery path.

## Current application guarantee

The application rejects lexical path escapes and resolves symlinks before allowlist checks. Approval requests are payload-bound, expire after ten minutes, and are single-use. Restricted MCP file operations validate and act through the same SFTP session, reducing the previous cross-session race. SFTP still lacks a portable descriptor-relative `openat` primitive, so concurrent symlink replacement may remain possible. OS/container isolation remains mandatory for hostile or multi-tenant hosts.
