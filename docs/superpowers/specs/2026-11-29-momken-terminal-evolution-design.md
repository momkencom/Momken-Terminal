# Momken Terminal — Product Evolution Design

**Date:** 2026-11-29  
**Status:** Approved for implementation  
**Repository:** `/home/barakanid/momken_projects/momken-terminal`

## Intent
Evolve Momken Terminal into a self-hosted, agent-native infrastructure workspace competing with Termalin while preserving the existing working SSH, SFTP, key-vault, tunnel, PostgreSQL, and MCP foundation. The primary audience is infrastructure operators who manage their own servers and want a strong human terminal workspace plus safely delegated AI-agent operations.

## Goals
- Make the AI Agent Control Center the first major product investment.
- Give each agent an independently managed identity, scope set, device allowlist, policy, and revocation path.
- Add approval gates for sensitive write and command execution effects, enforced by the Go API rather than UI-only checks.
- Make agent activity observable through audit/activity views without storing secrets or command output unnecessarily.
- Improve workspace UX with a consistent shadcn/ui v4 design system and Taste-guided visual quality.
- Continue Arabic-first RTL and English LTR, responsive layouts, and light/dark themes.
- Expand operations and file workflows only when backed by working API behavior.

## Non-goals
- Rewriting the application or replacing Next.js, Go, PostgreSQL, or shadcn/ui.
- Replacing SSH with browser-side SSH.
- Sending private keys or passwords to browser JavaScript or AI agents.
- Exposing arbitrary local machine shell access through MCP.
- Claiming live monitoring, recordings, or database functionality before those services exist.
- Introducing Momken Identity or SQLite into the current local/on-prem development workflow.

## Existing foundation
The repository currently has a Next.js App Router frontend, Go API, PostgreSQL migrations, SSH terminal sessions, SFTP browsing and file operations, Monaco editor, SSH key vault, host-key pinning and diagnostics, multi-hop ProxyJump, local/remote/SOCKS5 tunnels, OpenSSH config import/export, and an MCP Streamable HTTP endpoint. MCP currently supports owner-scoped device listing, diagnostics, file listing/reading/writing, and remote command execution with read/write/exec scopes and audit events. Token administration currently uses a server-side MCP admin key and token scopes are global to the token rather than per-device.

## Approaches considered
1. **Incremental evolution (selected):** retain the current architecture and extend existing MCP token, authorization, audit, and UI paths. This minimizes risk and preserves working features.
2. **Full rewrite / new platform:** replace major frontend and backend layers. Rejected because it discards substantial working SSH and security behavior and delays value.
3. **UI-only clone first:** reproduce competitor screens before adding backend controls. Rejected because visual controls without server-enforced authorization create misleading security affordances.

## Product design

### A. Agent Control Center — first priority
- Agent inventory: name, status, token age, last-used time, scope summary, allowed devices, and revocation state.
- Agent details: permissions, device access, policy, recent activity, and connection instructions.
- Credentials: show a newly created bearer token once; store only token hashes; allow independent revocation and rotation.
- Device allowlists: optional per-token host restrictions, enforced for every MCP tool before SSH/SFTP effects.
- Policies: read-only by default; write and exec opt-in; command restrictions and path restrictions enforced server-side.
- Approvals: configurable approval requirement for sensitive operations. Pending requests bind actor, token, device, exact operation and payload digest, expiry, and one-time approval state. Check approval immediately before the protected side effect.
- Audit: record actor/token, operation, device, authorization decision, approval reference, result status, duration, and safe metadata. Never store credentials or raw secret-bearing terminal input.

### B. Human workspace UX
- Navigation organized around Workspace, Operations, Automation, and Administration.
- Overview uses real API-backed counts and recent events, with honest empty/loading/error states.
- Terminal remains the central operator surface, with persistent tabs and clear connection lifecycle.
- Hosts, Files, Keys, Tunnels, Agents, and Audit use consistent page headers, actions, filters, empty states, and responsive behavior.
- Keep semantic design tokens, compact controls, clear hierarchy, accessible focus, and monospace treatment for infrastructure values.

### C. Operations roadmap
After the Agent Control Center foundation:
1. Session recording/replay with explicit retention and secret-redaction design.
2. Real server metrics and alerting, only where a trusted metrics source is configured.
3. Dual-pane SFTP and safer host-to-host transfer.
4. Database workspace using PostgreSQL-first adapters.
5. Team/cloud features only as a separate future scope.

## Security and architecture constraints
- Go API remains the enforcement boundary for identity, scope, host allowlists, command/path policy, approval state, and audit.
- UI visibility is not authorization.
- MCP tool schemas must not imply permission; every handler independently checks authorization before effects.
- Preserve strict SSH host-key verification and owned-host/jump-chain validation.
- Use bounded request sizes, execution timeouts, output limits, and context cancellation.
- Approval records must be replay-resistant and expire; approval cannot authorize a different payload.
- Database changes use ordered PostgreSQL migrations and safe constraints/indexes.
- Existing local/on-prem development ports and SSH forwarding remain the test path; no production deployment or public exposure is implied.

## Delivery sequence
1. **Design and contract:** document agent identity, policy, device access, approval, audit, and UI flows.
2. **Backend safety core:** schema/migrations, authorization model, host allowlists, policy evaluation, approval lifecycle, tests.
3. **Agent Control Center UI:** inventory, details, create/revoke, permissions, device assignment, pending approvals, activity.
4. **MCP integration:** ensure every existing tool passes through shared policy and approval checks; add contract/integration tests.
5. **UX refinement:** apply Taste design guidance and shadcn composition to workspace screens; maintain Arabic/English and theme support.
6. **Verification:** Go tests, frontend tests, lint, production build, API integration checks, and manual responsive/RTL smoke checks.
7. **Next operations modules:** recording, monitoring, SFTP enhancements, database workspace, each separately designed and verified.

## Acceptance criteria
- Read-only remains the default for newly created agents.
- Each token can be limited to selected saved hosts, with enforcement verified for every MCP tool.
- Write/exec actions are rejected when scope, host allowlist, policy, or required approval is missing.
- Approval is single-use, expires, and is bound to the exact operation and payload.
- Revoked tokens immediately lose access.
- Audit events identify the acting agent and decision without leaking credentials or sensitive command contents.
- Agent screens work in Arabic RTL and English LTR, light and dark themes, and mobile/desktop layouts.
- Existing SSH, SFTP, key-vault, tunnel, and MCP behavior remains covered by regression tests.

## Decisions for implementation
- Command allowlist grammar and default-deny behavior: define during backend design; recommended default-deny for exec.
- Approval defaults: recommended for all writes and command execution until the owner explicitly configures a less restrictive policy.
- Approval channel for first local/on-prem release: in-app owner approval only; no external notifications initially.
- Session recording retention and redaction rules: defer to its own design.

