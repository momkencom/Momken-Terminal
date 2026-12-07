# Momken Terminal — Product, Architecture & UX Design

**Document status:** Current implementation baseline  
**Product:** Momken Terminal  
**Repository:** `momken-terminal`

This document describes the intended product shape and the architecture/UX constraints that new work must preserve. It is not a claim that every roadmap capability is already shipped. For exact shipped behavior and operational limits, cross-check `README.md`, source code, migrations and feature-specific documents under `docs/`.

## 1. Product vision

Momken Terminal is a self-hosted, web-first workspace for securely operating remote infrastructure. It combines SSH terminal access, SFTP file management, host identity and key management, an outbound device agent, operational monitoring and an MCP interface for AI coding agents.

The product should feel like a reliable operator workstation: direct, responsive, transparent about live state, and safe around privileged operations. It is not a generic cloud shell that silently provisions or modifies infrastructure.

### Primary work areas

1. **Devices** — Agent Connector is the primary enrollment path: create a short-lived verification code, run one install/enroll command, and let the outbound Agent register itself. Manual SSH/SFTP is the secondary path for human-operated servers and app sessions.
2. **Terminal** — full-screen interactive SSH/Agent PTY workspace, multiple tabs, session history, a clear Back action and SSH port-forwarding controls.
3. **Files** — full-screen remote SFTP/Agent file manager with root/home navigation, breadcrumbs, parent navigation, bounded transfers, previews and checksum-guarded text editing.
4. **Device operations** — separate selected-device overview, Docker containers, database services and active-process screens.
5. **AI Agents / MCP** — OAuth and manual token connections, scoped MCP tools, host grants, policies, approvals and audit visibility. AI clients use MCP and the enrolled Agent connector for supported device operations.

Supporting capabilities such as monitoring, resource history, alerts, background jobs, SSH keys and tunnels should be integrated into these work areas rather than creating an uncontrolled collection of top-level modules.

### Product principles

- Self-hosted control: the operator owns the server, database and SSH trust configuration.
- Explicit trust: no automatic SSH host-key acceptance and no silent privilege escalation.
- Least privilege: per-user ownership, token scopes, device grants and optional path/command restrictions are enforced by the API.
- Observable operations: show actual state, timestamps and errors; never fabricate live metrics or imply an operation succeeded before confirmation.
- Safe defaults: bounded file sizes, timeouts, session counts and output; destructive operations are explicit.
- Arabic and English are first-class, with correct RTL/LTR behavior throughout.

## 2. Technology baseline

| Layer | Technology | Responsibility |
|---|---|---|
| Web | Next.js App Router, React, TypeScript | Application shell, pages, client interactions and same-origin proxying |
| UI | Tailwind CSS v4, shadcn/ui v4, Base UI primitives, Lucide | Design tokens, accessible components and responsive layouts |
| API | Go 1.25+ | HTTP API, authorization, orchestration, audit and MCP transport |
| Database | PostgreSQL | Durable users, hosts, credential metadata, policies, sessions, monitoring and audit data |
| SSH/SFTP | Go SSH and SFTP libraries | Verified remote terminal and filesystem operations |
| MCP | Official Go MCP SDK, Streamable HTTP | AI-agent tool discovery and invocation |
| Device agent | Go executable | Outbound enrollment, task polling, filesystem and terminal task execution |
| Editor | Monaco-based browser editor | Bounded remote text editing with optimistic version checks |

PostgreSQL is the only application database. SQLite is not an approved fallback. Database schema changes are delivered as ordered SQL migrations under `services/api/migrations/`.

## 3. Repository architecture

```text
apps/web/
  src/app/                 Next.js routes, root layout and global tokens
  src/components/          Product workspaces and composed UI
  src/components/ui/       Shared shadcn/ui primitives
  src/hooks/               Reusable React hooks
  src/lib/                 Typed helpers, data transforms and tests

services/api/
  cmd/api/                 HTTP API executable
  cmd/agent/               Outbound device-agent executable
  internal/httpapi/        Routes, handlers, middleware and MCP integration
  internal/hosts/          Host-domain behavior
  internal/terminal/       SSH terminal, session and tunnel behavior
  internal/agentfs/        Agent-side filesystem safety
  internal/agentprotocol/  Agent task protocol
  internal/keyvault/       SSH key vault behavior
  internal/secretbox/      Credential encryption primitives
  internal/sshconfig/      OpenSSH config parsing/export
  internal/composepreview/ Compose preview functionality
  migrations/              Forward-only PostgreSQL schema changes

docs/
  ROADMAP.md
  security/                Security guidance and threat constraints
  superpowers/specs/       Approved feature specifications
  superpowers/plans/       Implementation plans

deploy/                    Deployment configuration and built artifacts
```

### Runtime topology

- The browser communicates with the Next.js application over HTTPS.
- Next.js proxies `/api/*`, `/mcp`, `/oauth/*`, `/.well-known/*`, `/agent/*` and ephemeral download paths to the Go API as configured in `apps/web/next.config.ts`.
- The Go API owns authorization, PostgreSQL access, encrypted credentials, SSH/SFTP operations, agent coordination and audit events.
- SSH connections originate from the API host and must verify the exact pinned host key against the configured trust material.
- Outbound agents initiate their connection to the API; enrolled devices do not need an inbound SSH port exposed to the Internet.
- The browser must never receive server-side SSH private keys or stored host passwords.

The development deployment currently uses a local API listener on `127.0.0.1:8081` and Next.js on `127.0.0.1:3000`. Keep the API listener private; expose the web application through the configured HTTPS reverse proxy. Do not assume local ports, domains or service names are universal across environments.

## 4. Core domain boundaries

### Hosts and device agents

A saved SSH host belongs to an owner and contains connection metadata plus encrypted authentication material or a reference to a vault key. Host trust is pinned independently. A changed or missing host key fails closed until an operator verifies and explicitly trusts the expected fingerprint.

An enrolled agent device uses a device-specific credential. Enrollment codes are short-lived and single-use; device credentials are not returned by list APIs. Agent Connector is the default device onboarding path and the enrollment/install command must use the current environment's configured API origin, never a hard-coded production URL.

The Agent filesystem root is the running process user's home directory by default. When the Agent is deliberately installed and run as root, its allowed filesystem root becomes /; normal OS permissions still apply and symbolic links remain rejected by the Agent filesystem layer. A non-root Agent must not claim access to system-wide paths.

Manual SSH/SFTP is the secondary human-operated connection path. SSH authentication may use password, private key or a vault key, but those are authentication choices within the same SSH/SFTP connection type—not separate device transports. SSH hosts and outbound-agent devices may share UI concepts, but their transport, capabilities and limits are not identical. Keep those differences explicit in API contracts and UI copy.

### Terminal sessions and tunnels

Terminal sessions are interactive PTYs backed by a verified SSH connection or an authenticated agent session. Opening Terminal enters an immersive full-screen workspace with its own Back action; session tabs and connection controls remain touch-friendly. Browser disconnection and remote-session termination are distinct lifecycle events. Session recovery behavior is process-local unless durable recovery is explicitly designed and implemented.

Tunnels are attached to an authenticated terminal session and must close when that session ends. Local and SOCKS listeners should remain loopback-bound by default. Any broader bind requires explicit operator intent and must honor SSH server policy.

### Files and editor

File operations must preserve the remote account's permissions and use the same trusted host/agent boundary as terminal access. The browser file manager is an immersive full-screen workspace with root and home shortcuts, breadcrumbs, folder entry and parent navigation. Root navigation succeeds only when the SSH account or Agent process has the required OS permissions. Enforce file-size caps before buffering content. Use safe path normalization and symlink checks. Writes should use optimistic SHA-256 checks and timestamped backups where supported. Do not silently overwrite existing files when the operation contract promises no-overwrite behavior.

Ephemeral download links are opaque, time-limited and single-use. Store only a token hash; constrain the file path and size; use private storage permissions; atomically consume the link; and remove expired files safely. The implementation has transport-specific transfer ceilings; inspect the code and README before changing or quoting them.

### MCP and OAuth

The MCP endpoint uses Streamable HTTP. OAuth authorization is resource-bound to the MCP endpoint and uses PKCE. Manual bearer tokens remain a separate optional integration method.

Every tool call must enforce, on the server:

- token validity and revocation state;
- required scope (`read`, `write`, `exec` and any more specific policy);
- allowed host/device grants;
- allowed filesystem roots and exact command restrictions when configured;
- approval policy before any protected side effect;
- bounded input, timeout, output and transfer limits;
- audit logging that excludes raw secrets and sensitive payload contents.

UI checkboxes, hidden controls or client-side filtering are never authorization. Persistent interactive shells must not be allowed to bypass a token's approval or command restrictions. Cross-origin requests must follow the configured exact public origin and CSRF/origin policy.

### Monitoring, jobs and alerts

Monitoring views are projections of real API data. Selected-device overview, Docker, database-service and active-process screens are separate destinations and refresh from the selected device. Docker inventory includes stopped containers; start, stop and restart require explicit confirmation, while logs are bounded and audited. Database services are currently identified from Docker container names/images and expose container lifecycle/log operations; do not present this as a SQL query editor or database credential manager. Process inventory is read-only. Monitoring commands and supported MCP diagnostics must work over both SSH and the outbound Agent transport. Distinguish current samples, historical samples, stale data and unavailable data. Background jobs need bounded execution, explicit status transitions, retention and output caps. Alerts need deterministic threshold/state semantics and must not be represented as live until the server reports them.

Server-sent events may improve freshness, but clients must handle reconnects, heartbeats and fallback refresh without duplicating side effects. Event streams remain authenticated and must not leak data across owners.

## 5. Security architecture

Security is an end-to-end property across browser, API, database, SSH and agent boundaries.

### Secrets and encryption

- Host credentials and SSH private keys are encrypted server-side using the existing AES-256-GCM secret-box boundary.
- Raw MCP/OAuth/agent/download tokens are not stored; use cryptographic hashes for lookup and revocation.
- Reveal one-time secrets only at the explicit creation/enrollment boundary and never return them from normal list endpoints.
- Keep `.env` out of version control. Commit only safe placeholders in `.env.example`.
- Never write terminal input, private file content, bearer values or credentials into logs or audit metadata.

### Authorization and isolation

- Enforce owner checks on every host, key, session, job, monitoring, alert and policy operation.
- Enforce host/device grants for every MCP tool call, not just during token creation.
- Validate filesystem scope after canonicalization and account for symlink behavior; do not describe application-level path filters as an OS sandbox.
- Use a dedicated least-privileged remote OS account. For command execution, prefer OS/container isolation in addition to application policy.
- Use parameterized SQL and bounded queries. Avoid exposing database or arbitrary local-shell tools through MCP.

### Audit and operational safety

Audit privileged operations with actor/token identity, target, action, outcome and safe metadata. Avoid raw command text, terminal keystrokes, credentials, file contents and bearer tokens. Audit records should help answer who did what, where, when and whether it succeeded without becoming a secret store.

Destructive or externally visible actions require clear intent and confirmation. Never silently trust host keys, deploy SSH keys, open public listeners, revoke devices, delete files or broaden network exposure.

## 6. UX and visual system

### Product character

Precise, calm, compact and dependable. Operational density is welcome when hierarchy remains clear. Avoid decorative dashboard clutter, fake metrics and oversized marketing-style cards.

### Foundations

- Component system: shadcn/ui v4, Base UI primitives, `base-nova` conventions.
- Styling: Tailwind CSS v4 with semantic OKLCH tokens in `apps/web/src/app/globals.css`.
- Icons: Lucide React.
- Typography: IBM Plex Sans Arabic as the primary family with suitable sans fallbacks; monospace for hostnames, commands, keys, hashes and terminal output.
- Direction: locale-aware RTL for Arabic and LTR for English.
- Density: compact operator UI; controls generally 32–36px, cards around 12px radius, subtle borders and restrained elevation.
- Responsive: design from a 360px phone viewport upward. Desktop uses a collapsible sidebar; phones use a fixed, safe-area-aware bottom navigation for Overview, Devices, Terminal and Files, while Agent enrollment, MCP access and selected-device operations remain available from the navigation drawer and selected-device quick navigation.
- Dashboard layout: metric cards use a two-column grid on phones and expand to four columns on wide screens. Recent devices render as compact, touch-friendly list rows on phones and as a data table on larger screens. Use horizontal scrolling only for genuinely dense data tables, not as the default mobile layout.
- Content width and spacing: keep the main workspace fluid with a readable maximum width; use compact 12–16px mobile gutters and progressively wider desktop gutters. Reserve bottom padding for fixed mobile navigation.
- Touch and motion: interactive targets should be comfortable for touch, active navigation must be visible without hover, and transitions should remain subtle and respect reduced-motion preferences.

### Semantic color roles

Use semantic tokens (`background`, `foreground`, `card`, `primary`, `secondary`, `muted`, `accent`, `destructive`, `border`, `input`, `ring`, sidebar tokens). Do not hard-code arbitrary palette colors in product components. Status must include text or an accessible label and must not rely on color alone.

### Component recipes

- Navigation: shared Sidebar primitives and clear active states.
- Actions: Button variants (`default`, `secondary`, `outline`, `ghost`, `destructive`) with consistent icon placement.
- Data: Card, Table, Badge, Skeleton, ScrollArea and Empty. Dashboard KPI cards share the same icon tile, label, tabular value and supporting-detail hierarchy.
- Device status: saved SSH connection metadata is shown as “Saved”, not “Online”. Only outbound Agent devices may show live Online/Offline state, based on the latest API-reported agent state. Always pair status color with text.
- Forms: FieldGroup, Field, FieldLabel, FieldDescription, FieldError, Input, Select and Textarea.
- Overlays: Dialog, Sheet, DropdownMenu, Popover and Tooltip; dialogs require a title and description.
- Feedback: shared Sonner toaster with success, info, warning and error semantics.
- Terminal: dedicated high-contrast monospace surface in a full-screen layout with a persistent Back action; never show a live indicator until the connection is confirmed.
- Files: full-screen explorer with root/home controls, breadcrumb segments, a parent-directory row, and touch-friendly file actions.
- Device operations: separate selected-device views for overview, Docker, database services and processes. Container actions require confirmation and clear outcome feedback.

Use the installed components under `apps/web/src/components/ui`. Do not introduce another component library or recreate a shared primitive locally without a compelling, documented reason.

### Accessibility and interaction

- Semantic HTML, visible keyboard focus and predictable tab order.
- Accessible names for icon-only actions; tooltips where they clarify non-obvious controls.
- Correct dialog focus management and descriptive labels.
- Respect reduced-motion preferences.
- Keep touch targets usable on phones and avoid hover-only essential actions.
- Preserve RTL ordering, alignment, directional icons and overlay placement.
- Provide explicit loading, empty, error, stale and success states.

## 7. Localization and content

Arabic and English are equal product languages. All user-facing strings must be localized; do not leave new feature labels, validation errors, tooltips or empty states in only one language. Avoid concatenating translated fragments when a complete localized sentence is clearer. Format dates, numbers and byte units according to the active locale while preserving machine-readable values in code and APIs.

Use accurate language for security guarantees. For example, say “application path restriction” rather than “sandbox” unless an OS-level sandbox is actually enforced. Explain when a capability differs between SSH and Agent transports.

## 8. Quality gates and verification

### Web

From `apps/web/`:

```bash
npm test
npm run lint
npx tsc --noEmit
momken-build -- npm run build
```

### API and agent

From `services/api/`:

```bash
go test ./...
go vet ./...
```

Build the API from `services/api/` with:

```bash
momken-build -- go build -o ../../deploy/bin/momken-terminal-api ./cmd/api
```

Use targeted integration tests with a separate test PostgreSQL database. Never run destructive tests against the development/application database.

### Acceptance expectations

- Authorization and ownership are tested at API boundaries.
- Invalid input, size limits, timeouts, cancellation and cleanup paths are tested.
- Concurrent or replay-sensitive operations have concurrency/replay tests.
- UI behavior is tested for Arabic/English, RTL/LTR, mobile/desktop, keyboard use and asynchronous stale responses.
- Production builds and service health are checked before claiming deployment success.
- A passing unit suite is not a substitute for a real authenticated end-to-end test when the claim depends on OAuth, MCP, SSH, SFTP, agent enrollment or browser streaming.

## 9. Current implementation notes and known boundaries

- Inspect the actual migration directory before adding the next migration; do not rely on a hard-coded migration number in older documentation.
- The web app uses Next.js 16 and the current build/test commands listed above.
- The API and agent are Go modules; inspect `go.mod` for the exact Go toolchain requirement.
- Terminal PTYs, SSH connections and background jobs have process-local runtime state unless a subsystem explicitly documents persistence.
- OAuth and manually generated MCP tokens coexist; they have different issuance and lifecycle flows.
- The browser's same-origin proxy is part of the security boundary. Do not expose the API listener directly as a shortcut.
- Some end-to-end scenarios require a real authorized MCP client, trusted SSH host key or enrolled agent. Mark these as unverified when such a credential/device is not available; never fabricate test credentials or use another host.

## 10. Change management

Before adding a major capability, update or add its specification under `docs/superpowers/specs/` and an implementation plan under `docs/superpowers/plans/` when the scope warrants it. Keep implementation phases small and independently verifiable. Update this document only when product direction, architecture, security invariants or design-system rules change; update README and feature docs for operational details and shipped behavior.
