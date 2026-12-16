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

The allowlist directories and every parent directory must be controlled by the Agent
operator and must not be writable by untrusted users. Do not place downloaded or
user-writable executables in an approved root. Keep executable and working-directory
roots narrow; never configure a broad system root such as `/`, `/usr`, or a home
directory shared with untrusted users.

The Agent still validates absolute clean executable paths, rejects shell executables,
bounds argv/environment and request sizes, and runs the child without a shell. The
path checks resolve symlinks before execution, but path validation followed by process
execution is not an fd-based launch and therefore does not eliminate every filesystem
time-of-check/time-of-use race. Trusted, non-writable allowlist roots are a required
part of this policy; use OS-level isolation for stronger hostile-local-user boundaries.

After changing the local config, restart the Agent. Existing enrollments do not gain
allowlists automatically, so local MCP execution remains denied until the operator
sets both fields explicitly.
