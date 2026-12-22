# Momken Terminal

A self-hostable, web-first infrastructure workspace inspired by modern SSH clients and agent-native terminal platforms.

## Product scope

- SSH terminal sessions with tabs, reconnect, scrollback and session restore
- Host folders, tags, snippets, per-host command history and jump hosts
- SFTP browser/editor and dual-pane transfers
- SSH key vault and key-agent boundary (private keys never reach browser JavaScript)
- Local/remote TCP forwarding and dynamic SOCKS5 proxy tunnels
- PostgreSQL-first database workspace, with adapters for additional engines
- Fleet watch grid, server metrics, alerts and session recording/replay
- Scoped agent access through MCP, command policies and audit trail
- Arabic/English UI, RTL, responsive layouts

## Frontend UI standards

- shadcn/ui CLI registry: official `@shadcn` registry, `base-nova` style, Base UI primitives, Tailwind CSS v4 and RTL enabled.
- Use the installed shadcn components in `apps/web/src/components/ui` for controls, fields, menus, overlays, data display, feedback and empty/loading states. Do not introduce a second component library or native custom-styled form controls.
- Compose pages from shared shadcn primitives (`Card`, `Field`, `InputGroup`, `Table`, `Item`, `Empty`, `Alert`, `AlertDialog`, `Tabs`, `Sidebar`, `DropdownMenu`, `Badge`, `Skeleton`, `Spinner`).
- Design system reference page: `/design-system`; authentication page: `/login`.
- Validate frontend changes with `npm test`, `npm run lint`, `npx tsc --noEmit` and `npm run build` from `apps/web`.

## Architecture

- `apps/web`: Next.js App Router, TypeScript and Tailwind UI
- `services/api`: Go HTTP API; owns database access, credential encryption and future SSH/SFTP sessions
- PostgreSQL 17: durable application data; no SQLite
- AES-256-GCM: host credentials are encrypted before persistence and never returned by API responses

## Local development

1. Copy `.env.example` to `.env` and set a random PostgreSQL password plus a 32-byte encryption key (`openssl rand -hex 32`). Keep `.env` private; it is git-ignored.
2. Start PostgreSQL 17 on `127.0.0.1:5433` (the development server uses an isolated `momken-terminal-postgres` container and `momken-terminal-pgdata` volume).
3. Apply every SQL migration in `services/api/migrations` in numeric order, from `001` through the latest numbered migration (currently `032`). Recheck this directory when updating the application; do not stop at an older migration number.
4. Start the API: `cd services/api && go run ./cmd/api`.
5. Start the web app: `cd apps/web && npm install && npm run dev`.

The API defaults to `127.0.0.1:8081`; Next.js proxies `/api/*` to it. The API supports independent individual accounts with PostgreSQL-backed sessions and per-account resource ownership. Keep the API bound to loopback behind the Next.js web application and HTTPS reverse proxy; do not expose port 8081 directly.

## Checks

- API: `cd services/api && go test ./...`
- PostgreSQL MCP approval integration tests (including a local ephemeral SSH server): set `MOMKEN_TEST_DATABASE_URL` to a **separate test database** with migrations `001`–`007` applied, then run `cd services/api && go test ./internal/httpapi -run '^TestMCPApprovalPostgres' -count=1`. These tests verify approval/rejection, payload binding, replay/concurrency protection, real SSH command gating, real SFTP write gating with verified timestamped backups, resolved-path symlink containment, and safe audit metadata. They are skipped when the variable is unset; never point it at the application database.
- Web: `cd apps/web && npm run lint && npm run build`

## Interactive SSH terminal

The terminal module creates a real remote PTY over SSH and streams output to xterm.js using an SSE output stream plus bounded HTTP input/resize requests. Session records are persisted in PostgreSQL; active SSH connections are held in the API process. A browser stream disconnect no longer destroys the SSH PTY: reconnecting to the same session stream resumes output delivery while the API process remains alive. Explicit disconnect closes the remote PTY. A 25-second SSH global-request keepalive detects dead connections and closes stale sessions. `GET /api/v1/terminal/sessions` lists the latest 30 sessions owned by the current user. Session lifecycle and input activity are audited, but terminal input contents are never stored; input audit metadata contains only the byte count. Session recovery is process-local and does not survive an API process restart. The terminal workspace supports up to eight independently mounted tabs; switching tabs preserves each xterm instance and remote PTY, while closing a tab explicitly terminates its session.

Before connecting to a host, verify its SSH host key out-of-band and add it to the API server's known_hosts file. Do not trust an unverified key scan. Example workflow:

1. Obtain the expected host-key fingerprint from the server administrator or another trusted channel.
2. Compare it with `ssh-keyscan -p 22 HOST | ssh-keygen -lf -`.
3. Only after the fingerprint matches, add the host key: `ssh-keyscan -H -p 22 HOST >> /home/barakanid/.ssh/known_hosts`.
4. Set `SSH_KNOWN_HOSTS` in the API environment if using a different file path.

Password and unencrypted private-key authentication are supported. SSH agent authentication is supported when the API process has a valid `SSH_AUTH_SOCK`. Encrypted private keys need to be unlocked before use. Host-key verification is strict; unknown or changed keys are rejected.

### Remote file browser (SFTP)

The Files workspace lists directories over a short-lived SSH/SFTP connection using the same saved host credentials and strict `known_hosts` verification as the terminal. The API endpoint is `GET /api/v1/hosts/{id}/files?path=.` and returns the canonical remote path plus directory entries. Remote paths are normalized as POSIX paths and NUL bytes are rejected. The browser does not bypass remote account permissions; the SSH user can only access files permitted by the remote server. Add the expected host key to the configured `SSH_KNOWN_HOSTS` file before connecting.

### SFTP file operations

The Files workspace supports directory creation, file upload (100 MiB maximum), file download (25 MiB maximum), rename, and delete. Uploads do not overwrite existing files; rename rejects an existing destination. Delete requires confirmation in the UI and removes files or empty directories (non-empty directories must first be emptied). Remote operations use the saved SSH credential, per-user host ownership checks, and strict host-key verification. Downloads are size-limited in memory; large-file streaming and recursive directory operations are intentionally not enabled in this release.

### Remote text editor and previews

The SFTP file browser includes a Monaco-based editor with language detection for common source/configuration formats, multiple open-file tabs, light/dark themes, and UTF-8 editing up to 2 MiB. Saves use optimistic SHA-256 version checks and create a timestamped backup in a sibling `.momken-backups/` directory before replacing the original. Image (PNG, JPEG, GIF, WebP, SVG, BMP, ICO) and PDF previews reuse the bounded 25 MiB download endpoint; other file types are not previewed. The editor's browser-side test suite runs with `npm run test` in `apps/web`.


### SSH key vault

The SSH Keys workspace can generate Ed25519 OpenSSH keys or import an existing OpenSSH private key (including passphrase-protected keys). Private key material is encrypted with the server's AES-256-GCM credential key before it is stored in PostgreSQL. The create/import response returns the private key once so the owner can copy it; list responses contain only metadata, public key material and the SHA-256 fingerprint. Private keys are never sent to the browser as part of normal list operations. Deleting a vault entry permanently removes its encrypted key record. Key deployment to remote `authorized_keys` and attaching vault keys to saved hosts are not enabled yet.


### SSH key deployment and host authentication

Saved hosts can use a key directly from the SSH key vault. The host stores only a foreign-key reference to the vault record; the API decrypts the private key server-side for SSH and SFTP operations. Passphrase-protected imports are unlocked during import and normalized to an unencrypted OpenSSH key before the server-side AES-256-GCM encryption step, so the passphrase itself is never stored. A vault key cannot be deleted while a saved host references it.

The SSH Keys workspace can explicitly install a selected public key on a selected saved host. This action connects using that host's configured authentication method, verifies its host key against strict `known_hosts`, creates or secures `~/.ssh` (0700), avoids duplicate key entries, writes `authorized_keys` with 0600 permissions, and preserves the previous file in a timestamped `authorized_keys.momken-backup-*` file before replacement. Existing files larger than 1 MiB are refused. No key is deployed automatically. This remote deployment path still requires a reachable SSH/SFTP server with its host key already trusted; no external host is implicitly trusted or modified.


### SSH host identity

Saved hosts can be probed for their SSH public host key without authenticating. The returned SHA256 fingerprint must be compared with a value supplied by the server administrator through an independent channel before explicitly trusting it in the Hosts screen. The API stores the exact public key per host and verifies it on terminal and SFTP connections; a changed or missing pin fails closed. Removing trust blocks SSH/SFTP until a new key is independently verified and trusted. Probing alone never trusts a key.


### SSH diagnostics and security history

The Hosts screen can run bounded, jump-aware DNS/reachability, SSH host-key and authentication diagnostics. Each jump is checked in order; authentication to a hop is attempted only after its exact pinned host key matches, and no later hop is contacted if trust or authentication fails. DNS for private hops is resolved by the preceding SSH server. Results include per-hop host, status, fingerprint and elapsed time without returning credentials. Host-key trust, rotation, removal, fingerprint probes and diagnostics are recorded in the security event history and the existing audit log.

### Persistent terminal workspace layout

The terminal workspace stores its tab layout in the browser's local storage (`momken-terminal.workspace.v1`): tab order, selected host IDs, display labels, and the active tab. The layout survives page refreshes and browser restarts on the same browser profile. Restored tabs reconnect only when the user presses Connect; live SSH sockets and credentials are never persisted. A restored host that no longer exists is reset to an unselected tab. Terminal output and command history are intentionally not persisted because they can contain passwords, tokens, and other secrets. Clearing the browser's site data removes the saved layout.

### SSH session history

The terminal workspace includes a collapsible session history panel backed by `GET /api/v1/terminal/sessions`. It displays the latest 30 sessions for the local user, including host, state, start time, and a short session identifier. Reopening a history item creates a new tab preselected to that host and starts a fresh SSH session only after the user connects. Historical session output and command input are not recorded or exposed by this panel.

### SSH port forwarding and SOCKS5 tunnels

The active terminal session now supports up to 16 process-local TCP tunnels: **Local** forwarding listens on the API server's loopback interface and dials the destination from the SSH server; **Remote** forwarding asks the SSH server to listen (loopback by default) and dials the destination from the API server; **Dynamic** creates a loopback SOCKS5 proxy on the API server and resolves/dials requested destinations through the SSH server. SOCKS5 currently supports unauthenticated CONNECT only (IPv4, IPv6 and domain names); UDP ASSOCIATE and SOCKS authentication are not enabled.

Local and SOCKS listeners are restricted to loopback. Remote listeners are also loopback-only by default; binding a remote listener to a non-loopback address requires an explicit UI approval and may additionally be prohibited by the SSH server's `GatewayPorts` policy. Treat public remote binds as sensitive exposure. Every tunnel uses the existing authenticated SSH session and its already-verified host key; tunnels are closed when stopped or when that SSH session ends. Tunnel state is in memory and does not survive an API process restart. The displayed local/SOCKS listener belongs to the API server, not the user's phone/browser; reaching it from another machine requires a separate secure network path (for example, an SSH port forward to the API host). Tunnel creation and closure are written to the audit log without storing credentials or traffic contents.

### SSH Jump Hosts (ProxyJump)

Saved hosts can optionally select another saved host as their **Connect through jump host**. Terminal sessions and SFTP/file operations traverse the saved chain from the first reachable bastion to the final host, supporting up to three jump hosts. Each hop uses its own saved authentication method and independently pinned SSH host key; no hop is trusted automatically. Jump hosts must belong to the same local user, and API validation rejects missing, cyclic, duplicate, or over-depth chains. The chain is stored using the existing `hosts.jump_host_id` relationship; no credentials are copied to the browser. Host-key probing follows the configured jump chain while observing the target key without trusting it or authenticating to the target. SSH servers must permit TCP forwarding (`AllowTcpForwarding`) for ProxyJump to work.

### OpenSSH Config Import / Export

The Hosts screen can import a pasted `~/.ssh/config` and export saved hosts as an OpenSSH config file. The parser supports `Host` (one literal alias per block), `HostName`, `Port`, `User`, `IdentityFile`, and `ProxyJump`, including comma-separated alias chains up to three hops. `Host *` defaults are supported. Wildcard/negated Host patterns, `Match`, `Include`, `ProxyCommand`, arbitrary ProxyJump endpoints and shell-command execution are deliberately rejected or not imported. The config parser is bounded to 64 KiB and 100 hosts.

Import creates saved hosts using the server-side SSH agent authentication method. An `IdentityFile` path is retained as a note/reference and exported again, but the referenced private key file is never uploaded or copied to the server. Configure a usable SSH agent on the API host before connecting imported hosts, or edit/create the hosts with another supported authentication method. ProxyJump aliases are resolved in dependency order and stored as the existing owned-host jump chain. Existing host aliases are reused rather than duplicated. Export emits the full parent chain in OpenSSH `ProxyJump` order; credentials and private key material are never included.

## MCP Server — AI agents for your devices

Momken Terminal exposes a remote Model Context Protocol server at `/mcp` using the official Go MCP SDK and Streamable HTTP transport. The endpoint is proxied by Next.js at `/mcp`. In the current local development setup it is `http://127.0.0.1:3000/mcp` (or your SSH-forwarded local URL). For a remote AI agent, publish the Next.js app behind your own HTTPS domain and use `https://YOUR-DOMAIN/mcp`; do not expose the API port 8081 directly.

### Available tools

| Tool | Scope | Behavior |
|---|---|---|
| `list_devices` | `read` | Lists only the current token owner's saved SSH hosts; never returns credentials |
| `device_diagnostics` | `read` | DNS/TCP/SSH/host-key/auth diagnostics |
| `list_files` | `read` | Lists a remote directory over verified SFTP |
| `read_file` | `read` | Reads UTF-8 text up to 2 MiB and returns SHA-256 |
| `upload_file` | `write` | Uploads Base64 file content up to 6 MiB; creates new files only and never overwrites |
| `write_file` | `write` | Writes text with SHA-256 optimistic concurrency and timestamped backup |
| `run_command` | `exec` | Runs a remote command over verified SSH; max 16 KiB command, 60 seconds and 64 KiB output |
| `terminal_sessions_list`, `terminal_session_open`, `terminal_session_write`, `terminal_session_read`, `terminal_session_resize`, `terminal_session_close` | `read` / `exec` | Manage owned interactive SSH and Agent terminal sessions |
| `terminal_tunnels_list`, `terminal_tunnel_create`, `terminal_tunnel_close` | `read` / `exec` | Manage local, remote and SOCKS forwarding attached to interactive SSH sessions |
| `host_create`, `host_delete` | `write` | Add or remove saved SSH devices; creation encrypts credentials and restricted tokens cannot expand their host scope |
| `ssh_config_parse`, `ssh_config_export` | `read` | Parse a safe, non-executable OpenSSH config subset and export only authorized saved hosts |
| `host_security_events` | `read` | Read host-key trust, rotation and connection security history |
| `ssh_keys_list`, `ssh_keys_create`, `ssh_key_delete`, `ssh_key_install` | `read` / `write` | Manage encrypted SSH key vault entries and install public keys without exposing private key material |
| `host_key_probe`, `host_key_history` | `read` | Probe presented SSH host keys and review trust/rotation history |
| `agent_enrollment_create`, `agent_revoke` | `write` | Create one-time Agent enrollment codes and revoke enrolled devices |
| `mcp_approval_status` | `read` | Read approval requests created by this token; owner decisions remain in the console |
| `audit_events_list` | `read` | Read recent account or selected-device audit events |
| `process_list`, `docker_list`, `systemd_services`, `system_metrics`, `monitoring_snapshot`, `monitoring_history`, `resource_alerts` | `read` | Inspect system health, processes, containers, services, monitoring and alerts |
| `docker_inspect`, `docker_logs`, `systemd_service_show`, `systemd_service_logs` | `read` | Inspect validated Docker and systemd resources without arbitrary shell input |
| `docker_container_action`, `systemd_service_action` | `exec` | Start, stop or restart validated resources with token approval policy |

### Connect an MCP client

Use the Streamable HTTP URL and a generated bearer token:

```json
{
  "mcpServers": {
    "momken-terminal": {
      "url": "https://YOUR-MOMKEN-TERMINAL-DOMAIN/mcp",
      "headers": {
        "Authorization": "Bearer mcp_REPLACE_WITH_TOKEN"
      }
    }
  }
}
```

Set `MCP_PUBLIC_ORIGIN` to the exact public origin of the web app (for local development, `http://127.0.0.1:3000`). Requests with an `Origin` header must match this value; cross-site requests are rejected. The MCP token is generated from the **AI agents & MCP** section. In the web console, an authenticated individual manages only their own MCP tokens and approvals through their account session. `MCP_ADMIN_KEY` is optional and retained only for headless administrative automation; if used, set at least 32 random bytes (for example `openssl rand -hex 32`). Agent tokens are random 256-bit secrets; only SHA-256 hashes are stored, the raw value is shown once, and tokens can be revoked independently.

Scopes are hierarchical: `read` is the default; `write` includes `read`; `exec` includes both `write` and `read`. Grant `exec` only to agents trusted to run commands on the selected devices. Every tool call creates an `audit_events` record. Command text and credentials are not stored in audit metadata; command calls record only a SHA-256 digest, exit code, output byte count and duration.

MCP requests require a bearer token. Cross-origin browser requests are blocked. The server uses the official MCP SDK's stateless Streamable HTTP transport and supports the current protocol plus compatible older clients. SSH host-key verification and the existing owned-host/jump-chain checks are reused for every operation. There is no arbitrary host discovery, local server shell, credential retrieval, or host-key bypass exposed as an MCP tool.

The API module now requires Go 1.25 or newer for the official MCP SDK. The Go toolchain directive in `go.mod` allows Go's automatic toolchain download when enabled.

### Agent host isolation and filesystem policy

New tokens can be restricted to selected hosts, absolute filesystem roots, and exact command allowlists. Write and command execution require a payload-bound, single-use human approval by default; approvals expire after ten minutes. See [SSH host hardening](docs/security/mcp-ssh-host-hardening.md) before enabling write or execution access. Application path checks resolve symlinks, but restricted MCP file operations now validate and act through the same SFTP session, reducing the cross-session race. SFTP lacks a portable descriptor-relative `openat` primitive, so a hostile remote process that can concurrently replace symlinks may still create a TOCTOU race. These controls are not an OS sandbox: use a dedicated restricted account and, for combined file and command access, a container/workspace boundary. Do not treat token allowlists as a substitute for server-side filesystem and process isolation.

## Momken Terminal core product

The product UI is intentionally limited to four work areas: **Devices**, **Terminal**, **Files**, and **AI Agents / MCP**. Browser access requires the owner login. New users can register according to `REGISTRATION_MODE` (open by default, invite_only, or closed). Existing accounts sign in with their own email and password. The legacy `LOCAL_USER_EMAIL` and `LOCAL_ADMIN_PASSWORD` settings are retained only for internal bootstrap/background compatibility; authenticated requests are scoped to the signed-in individual.

### MCP and OAuth

- Streamable HTTP MCP endpoint: `/mcp`.
- Protected-resource metadata: `/.well-known/oauth-protected-resource/mcp`.
- Authorization-server metadata: `/.well-known/oauth-authorization-server`.
- Dynamic client registration: `POST /oauth/register`.
- Authorization Code + PKCE (S256): `/oauth/authorize` and `/oauth/token`.
- OAuth access tokens are short-lived (one hour), stored only as SHA-256 hashes, restricted to the devices selected on the consent screen, and accepted as MCP bearer tokens. Rotating refresh tokens expire after 30 days, are stored only as SHA-256 hashes, and are bound to the client, resource, scopes and approved devices. Reuse of a rotated refresh token revokes its token family. Authorization codes are single-use and expire after two minutes. OAuth resource indicators must identify the exact `/mcp` endpoint.
- The existing manually created MCP keys remain available as an optional local integration method.

The MCP catalog additionally includes host creation/deletion, safe SSH config parsing/export, SSH key-vault management, host-key probe/trust/untrust/history, bounded monitoring and resource operations, Agent enrollment/revocation, audit/security events, interactive terminal sessions and port-forwarding tunnels, plus the complete SFTP/file workflow. The catalog is capability-oriented: private keys, credentials, arbitrary local server shell access, and host-key bypass are not exposed.

Write, delete, rename, mkdir, host-key trust changes, Agent revocation, interactive terminal input/resize/close, tunnel creation/closure and command operations require the corresponding MCP scope. Approval-required tokens create a one-use, payload-bound approval request before any protected side effect. Approval summaries contain hashes and metadata, never file or terminal input contents. Persistent interactive shells are refused when approvals or exact-command allowlists are enabled, because a shell would otherwise bypass those controls. Manual tokens can explicitly enable full persistent shells; the UI warns that this disables per-action approval and exact command matching. Background jobs are bounded to 60 seconds and are held in API memory (they do not survive an API restart).

Apply all numbered migrations in order, including `018_mcp_approval_tool_coverage.sql`, before starting the API. Do not expose the OAuth issuer on a public domain until `MCP_PUBLIC_ORIGIN` is set to that exact HTTPS origin and the reverse proxy routes `/mcp`, `/oauth/*`, and `/.well-known/*` to the API.

## Outbound Momken Terminal Agent

Linux devices can connect to `https://terminal.momken.com` without exposing an inbound SSH port. In the **AI agents & MCP → Connect devices with Agent** panel, create a one-time enrollment code, then run the generated command on the target Linux device. The code expires after ten minutes and can be redeemed once. The agent receives a device-specific bearer credential; only its SHA-256 hash is stored by the API.

New device onboarding is SSH-first: save the server hostname/IP, SSH port, username, and password or private key in **Devices** first, then generate the Agent enrollment command for that saved host. Enrollment attaches the Agent channel to the same device identity; new Agent-only device creation is disabled so the inventory cannot create a duplicate record. Existing Agent-only records remain supported for backward compatibility.

Supported agent binaries are published for Linux `amd64` and `arm64` at:
- `/downloads/momken-terminal-agent-linux-amd64`
- `/downloads/momken-terminal-agent-linux-arm64`

The Agent now supports outbound HTTPS enrollment, authenticated task polling, bounded command execution, and filesystem tasks. The Files workspace routes list/read/write/mkdir/delete/rename/upload/download operations to Agent devices; MCP file tools use the same transport. The agent filesystem is rooted at the enrolled OS user home directory, rejects parent traversal and symlink path components, and uses checksum-guarded writes with timestamped backups. Agent transfers are currently capped at 6 MiB per file and text editing at 2 MiB; direct SSH keeps its existing larger transfer limits.

The Terminal workspace supports interactive PTY sessions over the outbound Agent connection, including streamed output, input, resize and close. The Agent opens a local login shell on the target device and polls the server for session input and resize events. MCP `ssh_exec` routes to enrolled agents while retaining token scope, device allowlist, exact-command policy, human approval, and audit checks. Keep the `momken-terminal-agent run` process running on the device.

Agent credentials are device-specific and are never returned by device-list endpoints. Use the **Revoke device** action in the Agent panel to delete the device record and revoke its credential. Do not share enrollment commands or device configuration files. The Agent currently targets Linux and macOS; published downloads are Linux amd64 and arm64. Run it as a dedicated, least-privileged OS user, not root unless the device workflow explicitly requires it.


## Individual accounts and email delivery

Momken Terminal uses individual accounts. New account registration is open by default and can be controlled with REGISTRATION_MODE:

- open — anyone can create an individual account (default).
- invite_only — registration requires the shared invitation code configured in REGISTRATION_INVITE_CODE.
- closed — new account registration is disabled.

Unknown registration modes fail closed. The public registration status is available at /api/v1/auth/registration; new accounts are created at /api/v1/auth/register and receive a normal secure web session. Passwords must be 12–72 bytes. Google and GitHub sign-in are not part of this release.

SMTP is configured through SMTP_HOST, SMTP_PORT (default 587), SMTP_USERNAME, SMTP_PASSWORD, and SMTP_FROM. SMTP delivery requires STARTTLS; credentials are never returned by the settings API. An authenticated account can inspect non-secret configuration at /api/v1/settings/email and send a test message to its own account email at /api/v1/settings/email/test.


## Environment setup

Generate a new environment file and strong random secrets without overwriting an existing file:

- Production: `make setup` (creates `.env.production`).
- Development: `make setup ENV=development` (creates `.env`).

The setup target uses OpenSSL to generate independent 32-byte random values for the PostgreSQL password, credential-encryption key, MCP admin key, and local admin password. It writes the file with permissions `0600`; when the file already exists, valid secrets and other settings are preserved while missing or invalid generated secrets are repaired. Keep these files out of version control and back up the credential-encryption key securely; losing or rotating it can make previously encrypted credentials unreadable.

For production, review `MCP_PUBLIC_ORIGIN`, `LOCAL_USER_EMAIL`, and `SSH_KNOWN_HOSTS` before deployment. Then run `make config` and `make deploy`. Development setup creates `.env` for the local API/PostgreSQL workflow; it does not start services automatically.


## Production deployment checklist

The production stack is defined in `deploy/production/compose.yaml`. It binds the web app to `127.0.0.1:3001`, the API to `127.0.0.1:8082`, and keeps PostgreSQL on the private Compose network. Put a maintained HTTPS reverse proxy in front of the web service; expose only ports 80/443 publicly and do not publish the API or PostgreSQL ports directly.

1. Provision a supported Linux host with Docker Engine, the Docker Compose plugin, OpenSSL, curl and a persistent disk for Docker volumes.
2. Point the production DNS name at the host and configure TLS at the reverse proxy. Proxy the web app to `127.0.0.1:3001`; preserve streaming requests and forward the MCP/OAuth paths as documented above.
3. Run `make setup`, then edit `.env.production`. Set a real `LOCAL_USER_EMAIL`, keep `REGISTRATION_MODE=closed` unless public signup is an explicit decision, and set `MCP_PUBLIC_ORIGIN` to the exact HTTPS origin (scheme + host, no path or trailing slash).
4. Create `/etc/momken-terminal/ssh/known_hosts` on the host with restrictive permissions (for example, `install -D -m 0600 /dev/null /etc/momken-terminal/ssh/known_hosts`). Add only independently verified SSH host keys; the Compose mount is read-only. The deployment preflight checks that this file exists and is readable.
5. Validate the resolved configuration with `make config`. For a non-default domain, use the same value for both settings, for example `make config PUBLIC_URL=https://your-domain.example`.
6. Run `make deploy` (or pass the matching `PUBLIC_URL`). The target backs up an already-running database, builds images, applies pending migrations through the API entrypoint, waits for API/web health, and checks both the local proxy and public HTTPS URL.
7. Verify `make status`, inspect `make logs-api` and `make logs-web`, test login and a low-risk read-only workflow, then verify that a fresh database backup can be listed and restored to a separate test database.

The backup script defaults to `$XDG_STATE_HOME/momken-terminal/backups/production` (or `$HOME/.local/state/momken-terminal/backups/production`) and accepts `BACKUP_DIR=/secure/path make backup`. Protect this directory and test restores regularly. Never run `docker compose down -v` against production data. Keep a copy of the exact previous application image/build and environment configuration for rollback; schema migrations are forward-only, so restore a tested database backup before rolling back across an incompatible schema change.

The external MCP integration marketplace in this branch is **not a production-ready remote connector**: it currently supports owner-scoped registration and management only. Remote authentication, handshake, tool discovery and invocation are not enabled. Do not advertise or enable outbound provider connections until those phases and their security/integration tests are complete.
