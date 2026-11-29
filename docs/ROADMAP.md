# Delivery roadmap

1. Foundation: workspace, API health, responsive dashboard shell, localization and design tokens.
2. Host access: host CRUD, encrypted credential storage, SSH handshake and persistent terminal WebSockets.
3. Files and keys: SFTP browser/editor, safe uploads/downloads, SSH key lifecycle.
4. Operations: command history/snippets, tunnels/jump hosts, multi-host watch grid.
5. Data and observability: PostgreSQL workspace, metrics, alerts, recording/replay.
6. Agent access: MCP tools, per-agent scopes, allowlists, read-only mode and immutable audit events.
7. Cloud/team: encrypted sync, invitations/roles, API keys, billing and admin settings.

Security gates: validate every trust boundary, never expose private keys to the browser, default agent/database access to read-only, audit privileged operations, and require explicit confirmation for destructive actions.