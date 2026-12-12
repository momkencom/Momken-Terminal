# Terminal-host Local MCP Runner

The host runner is a separate Linux process. The API reaches it only through a private Unix-domain socket; the MCP servers themselves use stdio and never open public listeners.

## Build

From the repository root:

```sh
cd services/api
go test ./cmd/local-mcp-runner ./internal/localmcprunner
go build -o /tmp/momken-terminal-local-mcp-runner ./cmd/local-mcp-runner
```

Install the binary as root-owned and non-writable by the runner identity:

```sh
sudo install -o root -g root -m 0755 /tmp/momken-terminal-local-mcp-runner /usr/local/bin/momken-terminal-local-mcp-runner
```

## Provision identities and directories

Create a dedicated unprivileged `momken-mcp-runner` account and a shared group `momken-terminal-shared`. Add the API service identity to that group. Do not run the runner as root. The API's numeric UID and the shared group's numeric GID must both be non-zero.

Install only reviewed MCP executables under `/usr/local/lib/momken-mcp`; keep them owned by root and not writable by the runner or API. Create `/var/lib/momken-mcp` for per-server working data. The runner refuses executables and working directories outside these roots, resolves symlinks before launch, and rejects shells.

Create `/etc/momken-terminal/local-mcp-runner.env` (root-owned, mode 0640, readable by the service) with:

```sh
MOMKEN_TERMINAL_API_UID=<numeric UID of the API service>
MOMKEN_TERMINAL_SHARED_GID=<numeric GID of momken-terminal-shared>
```

Enable the service:

```sh
sudo install -m 0644 deploy/systemd/momken-terminal-local-mcp-runner.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now momken-terminal-local-mcp-runner
```

Set the API service environment to:

```sh
LOCAL_MCP_RUNNER_SOCKET=/run/momken-terminal-local-mcp/runner.sock
```

Ensure the API process has the `momken-terminal-shared` supplementary group and restart it after changing group membership. The runner checks Linux `SO_PEERCRED` on every accepted socket connection and accepts only the configured API UID. The socket is mode 0660 and its group is explicitly set.

## Operational controls

- The service is not enabled automatically by application deployment.
- No TCP/HTTP listener is created by the runner.
- The runner requires both `--peer-uid` and `--socket-gid`; it refuses to start without them.
- Default executable and working-directory roots are intentionally narrow.
- Child processes receive only the explicitly configured environment, a bounded timeout, and process-group cleanup.
- API host-local definitions cannot be enabled unless the configured socket exists.
- Keep this feature disabled until the host identities, group membership, executable ownership and service sandbox have been reviewed by an operator.

The runner is Linux-only. This is an initial stateless stdio bridge; persistent per-server lifecycle supervision, deployment automation, and production host validation remain separate follow-up work.
