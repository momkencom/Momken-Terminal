# Device Agent local MCP execution policy

The Device Agent keeps local MCP execution disabled until an operator configures both
allowlists in the Agent's local JSON configuration file. These settings are local
operator policy; they are not accepted from task payloads or changed by the server.

Add the following fields to the existing Agent config (preserve the enrollment fields):

```json
{
  "local_mcp_executable_roots": [
    "/opt/momken/local-mcp/bin"
  ],
  "local_mcp_working_directory_roots": [
    "/var/lib/momken/local-mcp"
  ]
}
```

Create these directories before enabling local MCP definitions. Install only reviewed
MCP executables under the executable root. The Agent resolves symlinks for both roots
and requested paths, then checks the resolved executable and working directory using
path-relative containment (not string-prefix matching). A missing or empty allowlist
denies execution. If a task omits its working directory, the first configured working
root is used.

The Agent enforces POSIX ownership and mode-bit checks on allowlist roots, every
ancestor, and every directory between an approved root and the requested path. The
executable file itself must also be owned by root or the Agent's effective user and
must not be group/other writable. Each directory component must be owned by root or
the Agent's effective user, and group/other write bits are rejected. Sticky writable parents (such as /tmp) are
permitted because the sticky bit prevents untrusted users from replacing another
user's child directory. Filesystem ACLs and mount-level policy are not represented by
ordinary mode bits; operators must ensure those controls do not grant untrusted write
access. Do not place downloaded or user-writable executables in an approved root. Keep executable and working-directory
roots narrow; never configure a broad system root such as `/`, `/usr`, or a home
directory shared with untrusted users.

The Agent still validates absolute clean executable paths, rejects shell executables,
bounds argv/environment and request sizes, and runs the child without a shell. The
path checks resolve symlinks before execution, but path validation followed by process
execution is not an fd-based launch and therefore does not eliminate every filesystem
time-of-check/time-of-use race. The ownership and mode checks reduce path-component
replacement risk but cannot close races involving filesystem ACLs, privileged actors,
or changes to the executable after validation. Trusted, non-writable allowlist roots
remain required; use OS-level isolation for stronger hostile-local-user boundaries.

After changing the local config, restart the Agent. Existing enrollments do not gain
allowlists automatically, so local MCP execution remains denied until the operator
sets both fields explicitly.
