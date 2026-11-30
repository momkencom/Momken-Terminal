# Momken Terminal Agent Control Center Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn each MCP token into a separately manageable agent identity with server-enforced device and operation policies, one-time approvals, and a usable bilingual control center.

**Architecture:** Extend the existing Go API and PostgreSQL schema; keep the Go API as the only authorization boundary. Enrich the existing MCP token endpoints and MCP handlers, then evolve the existing Next.js agent screen to manage those capabilities. Preserve the current SSH, token hashing, host-key validation, and audit behavior.

**Tech Stack:** Go 1.25, net/http, database/sql, PostgreSQL migrations, MCP Go SDK, Next.js 16, React 19, TypeScript, Tailwind CSS 4, shadcn/ui Base UI, existing test runners.

**Spec:** `docs/superpowers/specs/2026-11-29-momken-terminal-evolution-design.md`

## Global Constraints

- Preserve Next.js, Go, PostgreSQL, SSH, MCP Streamable HTTP, and shadcn/ui; no rewrite.
- No SQLite and no Momken Identity.
- Keep the current local/on-prem development and SSH port-forwarding workflow; do not deploy or expose a production service.
- Newly created agents are read-only unless the owner explicitly enables additional capabilities.
- Enforce token scopes, host allowlists, command/path policy, and approvals in Go before any SSH/SFTP side effect.
- Store only token hashes; display a newly generated bearer token once.
- Never put credentials, private keys, or raw command text in audit metadata.
- Preserve strict SSH host-key verification, owner scoping, bounded payloads, execution timeouts, output limits, and request cancellation.
- Maintain Arabic-first RTL, English LTR, and light/dark theme support.
- Use existing dependencies and project conventions; no new dependency without a demonstrated need.

## Review Focus

1. **Cross-agent/cross-owner access:** an agent must never list or operate on another user's hosts; cover token CRUD and all MCP tools.
2. **Host allowlist bypass:** unknown, empty, deleted, jump-chain, and disallowed host IDs must fail closed before connection.
3. **Approval replay or payload substitution:** expired, consumed, revoked-agent, wrong-tool, wrong-host, and altered-payload approvals must fail.
4. **Path traversal and command policy bypass:** traversal, sibling-prefix paths, shell metacharacters, empty allowlists, and whitespace variations must not widen access.
5. **Migration and compatibility:** existing tokens must remain valid with safe defaults, and rollback/deploy ordering must not break existing MCP reads.

---

### Task 1: Add persistent agent policy and approval records

**Files:**
- Create: `services/api/migrations/007_mcp_agent_policies.sql`
- Test: `services/api/internal/httpapi/mcp_test.go` (migration contract assertions where supported by the existing test setup)

**Interfaces:**
- Existing `mcp_tokens` remains the agent identity table.
- Add token policy fields with safe defaults: `require_approval` true for write/exec, `allowed_paths` defaulting to an empty array (deny writes until configured), and `allowed_commands` defaulting to an empty array (deny exec until configured).
- Add `mcp_token_hosts(token_id, host_id)` with foreign keys and unique pair constraint.
- Add `mcp_approvals` with owner, token, host, tool, payload SHA-256, status, requested/expiry/decision/consumed timestamps and safe decision metadata. Constrain status to pending/approved/rejected/consumed/expired and index pending approvals by owner/time.
- Existing tokens receive read-only-safe policy defaults; migration must not grant write/exec access beyond their existing scopes without an explicit policy configuration.

- [ ] **Step 1: Add migration contract tests** for required tables, columns, defaults, foreign keys, status constraints, and indexes using the repository's established migration-test approach.
- [ ] **Step 2: Run the focused migration test** and confirm it fails because migration 007 is absent.
- [ ] **Step 3: Implement migration 007** with idempotent DDL where consistent with migrations 001–006; cascade token/host deletion safely and retain approval auditability without retaining raw payloads.
- [ ] **Step 4: Run the migration test and API Go tests**; verify old token rows receive safe defaults.
- [ ] **Step 5: Commit** as `feat(api): add MCP agent policy and approval schema`.

### Task 2: Expose agent inventory, host assignment, and policy management

**Files:**
- Modify: `services/api/internal/httpapi/mcp.go`
- Modify: `services/api/internal/httpapi/handler.go`
- Test: `services/api/internal/httpapi/mcp_test.go`

**Interfaces:**
- Extend `mcpAuth` with the authenticated token ID and loaded policy; keep user ID and scopes.
- Extend `mcpTokenCreateInput` with optional `host_ids`, `allowed_paths`, `allowed_commands`, and `require_approval`; omitted policy values remain deny-by-default for write/exec.
- Extend `mcpTokenInfo` with host IDs, policy fields, and computed active/revoked status.
- Add `PUT /api/v1/mcp/tokens/{id}` for owner-scoped policy and host assignment updates. Keep existing GET/POST/DELETE routes compatible.
- Validate every assigned host belongs to the local owner. Empty host assignment means no device access, not unrestricted access.
- Use bounded JSON bodies, unknown-field rejection, single-object decoding, and consistent error responses.

- [ ] **Step 1: Write failing tests** for default read-only creation, foreign-owner host assignment rejection, unknown host rejection, empty allowlist denial, owner-scoped updates, and policy validation.
- [ ] **Step 2: Run the focused tests** and confirm they fail for missing policy fields/route behavior.
- [ ] **Step 3: Implement token policy loading and CRUD** with SQL queries scoped by both token ID and owner ID; preserve token-hash-only storage and one-time secret display.
- [ ] **Step 4: Run focused tests and `go test ./...`** from `services/api`.
- [ ] **Step 5: Commit** as `feat(api): manage MCP agent access policies`.

### Task 3: Implement one-time, payload-bound approvals

**Files:**
- Create: `services/api/internal/httpapi/mcp_approval.go`
- Modify: `services/api/internal/httpapi/mcp.go`
- Modify: `services/api/internal/httpapi/handler.go`
- Test: `services/api/internal/httpapi/mcp_test.go`

**Interfaces:**
- Add `GET /api/v1/mcp/approvals` for the local owner's pending requests.
- Add `POST /api/v1/mcp/approvals/{id}/decision` accepting only `approve` or `reject`.
- Add internal helpers to create a pending approval and atomically consume an approved approval using token ID, host ID, tool name, payload digest, expiry, and status.
- Extend write/exec MCP tool inputs with optional `approval_id`. When approval is required and no valid approval is supplied, create a pending request and return a safe message containing its ID; do not perform the protected effect.
- First-release approver is the local owner via the existing MCP admin-key-protected API. Never expose the admin key to the agent or browser storage.
- Approval is one-use, expires after 10 minutes, and is bound to a canonical digest of the exact host/tool/path/content-or-command/expected-version/timeout payload. The approval check/consume happens immediately before the side effect.

- [ ] **Step 1: Write failing tests** for pending creation, approve/reject, expiry, replay, wrong token, wrong host, wrong tool, altered payload, and concurrent double-consumption.
- [ ] **Step 2: Run focused tests** and verify they fail for absent approval lifecycle.
- [ ] **Step 3: Implement transactional approval lifecycle** with conditional UPDATE/RETURNING consumption so only one request can consume an approval.
- [ ] **Step 4: Run focused tests and `go test ./...`**; verify no SSH/SFTP side effect is called when approval validation fails.
- [ ] **Step 5: Commit** as `feat(api): add one-time MCP operation approvals`.

### Task 4: Enforce agent policy across every MCP tool

**Files:**
- Modify: `services/api/internal/httpapi/mcp.go`
- Test: `services/api/internal/httpapi/mcp_test.go`

**Interfaces:**
- Centralize per-request checks in helpers used by every tool: scope, token host allowlist, owner-scoped host loading, allowed path roots, allowed exact command entries, and approval consumption.
- `list_devices` returns only assigned hosts; an empty host allowlist returns no devices.
- All host-specific tools reject unassigned hosts before DNS, SSH, or SFTP operations.
- `list_files` and `read_file` require read scope and a host allowlist match; `write_file` additionally requires write scope, a boundary-safe allowed path, and approval when configured.
- `run_command` additionally requires exec scope, an exact command allowlist match (default deny), and approval when configured. Do not interpret shell commands or attempt unsafe partial/prefix matching.
- Preserve existing host-key checks, output/time bounds, context cancellation, and safe audit metadata. Record token ID, tool, host, decision, approval reference, duration/result where available; do not record raw command or file content.

- [ ] **Step 1: Add failing MCP tool tests** for all six tools against allowed/disallowed hosts and each policy boundary, including path traversal and exact-command matching.
- [ ] **Step 2: Run focused tests** and verify they fail because tool handlers currently authorize only global scopes.
- [ ] **Step 3: Route all six tool handlers through the shared policy helpers** and ensure checks occur before any network or filesystem effect.
- [ ] **Step 4: Run `go test ./...`** and add an integration test using the existing MCP in-memory transport for the exposed tool contract and authorization outcomes.
- [ ] **Step 5: Commit** as `feat(mcp): enforce per-agent device and operation policies`.

### Task 5: Build the Agent Control Center UI

**Files:**
- Modify: `apps/web/src/components/mcp-token-manager.tsx`
- Modify: `apps/web/src/app/page.tsx` only if navigation labels or section composition need adjustment.
- Test: add focused tests under `apps/web/src/lib/` for policy serialization/validation if logic is extracted there.
- Design assets: install and read the upstream Taste Skill in the project before implementing visual changes; preserve the current Base UI shadcn setup.

**Interfaces:**
- Keep the existing `MCPTokenManager({ locale })` entry point.
- Agent inventory displays name, status, created/last-used times, scopes, assigned-host count, approval policy, and revoke action.
- Agent create/edit UI supports host assignment, read/write/exec scopes, allowed path roots, exact allowed commands, and approval requirement.
- Pending approvals display agent, device, operation summary, requested time, expiry, and approve/reject actions; do not display secrets or full command/file payloads.
- Newly generated bearer tokens remain one-time reveal and copy; admin key remains in component memory only.
- All labels, validation messages, loading/empty/error states, and actions are localized in Arabic RTL and English LTR; preserve light/dark tokens and responsive layout.

- [ ] **Step 1: Add failing tests** for policy serialization and validation (empty host selection, empty command allowlist, path-root normalization, and default read-only state).
- [ ] **Step 2: Run the focused frontend tests** and confirm the new policy behavior is absent.
- [ ] **Step 3: Install/read upstream Taste Skill assets and inspect existing shadcn components**; implement the agent inventory, create/edit policy flow, and approval queue by composing installed components.
- [ ] **Step 4: Run frontend tests, lint, typecheck, and production build**; verify Arabic RTL, English LTR, light/dark, keyboard focus, mobile layout, and loading/empty/error states in the running dev app.
- [ ] **Step 5: Commit** as `feat(web): add MCP agent control center`.

### Task 6: End-to-end verification and local development handoff

**Files:**
- Modify tests/docs only where verification discovers a real gap.
- Update: `docs/superpowers/specs/2026-11-29-momken-terminal-evolution-design.md` status and implementation notes after all acceptance criteria pass.

**Interfaces:**
- No new public API beyond Tasks 2–3.
- Local development remains on existing ports and SSH forwarding; no production deploy, DNS, external auth, or public exposure.

- [ ] **Step 1: Run backend checks**: `cd services/api && go test ./...`.
- [ ] **Step 2: Run frontend checks**: `cd apps/web && npm test && npm run lint && npx tsc --noEmit && npm run build`.
- [ ] **Step 3: Run migration against the development PostgreSQL database** only after confirming the configured database is the local development database and a recoverable backup exists.
- [ ] **Step 4: Start/restart local API and frontend dev services** using the repository's existing scripts; verify health and the agent screen through the existing SSH port-forward workflow.
- [ ] **Step 5: Perform MCP smoke checks** with read-only token, assigned/disallowed hosts, rejected unapproved write/exec, approved one-time operation, replay rejection, and immediate revoke.
- [ ] **Step 6: Record actual command outputs, unresolved failures, and any deferred items**; do not claim a check passed unless it ran and passed.

---

## Implementation rulings

- Treat an MCP token as the first-release agent identity; do not introduce a second identity subsystem.
- An empty host allowlist means zero access, never “all hosts”.
- Command allowlist uses exact command strings and defaults to deny; no shell parser or prefix grammar in this phase.
- Allowed path roots use normalized POSIX paths with segment-boundary checks; empty roots deny writes.
- Require approval by default for write and exec; first release approval is local in-app owner approval and expires after 10 minutes.
- Existing legacy tokens retain their current scope grants but receive empty host/path/command policy defaults; they must be explicitly configured before accessing any device under the new allowlist enforcement.
- Session recording, metrics, database workspace, team/cloud features, external approval notifications, and public deployment remain out of this plan.
