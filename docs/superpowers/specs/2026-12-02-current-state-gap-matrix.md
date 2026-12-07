# Momken Terminal — Current-State Gap Matrix

**Date:** 2026-12-02
**Scope:** Read-only discovery for the approved individual-account / hybrid-device design.
**Baseline:** branch `work/individual-hybrid-terminal-20261202`; no runtime behavior changed by this assessment.

## Executive findings

| Area | Current state | Assessment | Evidence / next action |
|---|---|---|---|
| Individual ownership | PostgreSQL resources generally carry `user_id`; host, MCP token, approval, job, monitoring, and alert queries commonly scope by owner. | **Unsafe / incomplete** | REST handlers frequently use `localUserID()`, which resolves the single configured `LOCAL_USER_EMAIL`, rather than the authenticated cookie session. Replace with session identity and test two real users before enabling registration. |
| Authentication | Email/password login, 14-day cookie sessions, open registration by default, invite_only shared-code mode, and closed mode exist. | **Implemented for first release** | Registration endpoint creates a bcrypt password hash and an authenticated session. Unknown modes fail closed. Google/GitHub remain deferred. |
| SMTP | Environment-based SMTP configuration, required STARTTLS delivery, non-secret settings endpoint, and authenticated self-test email endpoint exist. | **Implemented; delivery provider unverified** | SMTP_HOST/PORT/USERNAME/PASSWORD/FROM are documented. Automated tests cover validation, disabled state, connection failure, and secret redaction; no real SMTP credentials/provider were supplied, so live delivery remains unverified. |
| Social login | No Google/GitHub account sign-in flow identified. | **Deferred by decision** | Keep out of first delivery. |
| Device identity | `hosts` is the canonical inventory table; migration 021 adds hybrid connection type and Agent enrollment linkage. | **Existing / partial** | PostgreSQL hybrid-device tests verify Agent enrollment links to an existing host and inventory lists one identity. Preserve. |
| Agent + SSH | Agent authentication uses device bearer token; host config stores SSH data; hybrid type is supported. | **Existing / partial** | `device_channel.go` chooses Agent when Agent-only or hybrid+fresh heartbeat, otherwise SSH. It does not accept a requested capability, so selection is not yet capability-aware. |
| MCP tools | Approximately 58 named tools are registered through a shared authenticated wrapper. Token scopes, host/path/command restrictions, approvals and audit exist in several paths. | **Existing / partial** | Scope mapping partly depends on tool annotations, description text, and name switch. Build a complete explicit tool policy matrix and verify every tool. |
| Ownership at MCP | MCP token auth resolves token owner; device listing and many host operations filter by `auth.userID`. | **Existing / partial** | Existing cross-owner MCP security tests are present. Extend to every tool and background operation. |
| REST API ownership | The web session guard now places the authenticated session user ID into request context; request handlers resolve ownership from that ID. | **Core fix implemented; endpoint audit ongoing** | `handler.go` and `oauth.go`; PostgreSQL tests prove a second user sees only their own hosts, MCP tokens, approvals, and jobs. Continue coverage for monitoring, alerts, Agent revoke/enrollment, terminal sessions, and downloads. |
| Additional ownerless lookups | Some lookups omit user predicates after an earlier ownership check or use host-bound Agent bearer credentials. | **Needs targeted review** | Examples include `isAgentHost` lookup by host ID and terminal-session reads by ID. Verify the authentication boundary for each; bind DB reads/writes to authenticated host/session where practical. |
| Approvals | MCP approvals are owner/token/host scoped; schema stores payload SHA-256 and status/expiry. | **Existing / partial** | Test one-time consumption, concurrent replay, exact payload binding, expiry, and actor/token revocation across all approval-capable tools. |
| Audit | Audit events have optional user owner, action/resource/metadata and MCP listing is owner-scoped. | **Partial** | Verify append-only behavior and secret redaction. Some metadata includes resource-specific diagnostics; audit retention is not defined per class. |
| Durable operations | PostgreSQL `remote_jobs` records user, token, host, status, output and timestamps. API restart marks in-flight jobs interrupted. | **Partial** | No explicit `uncertain` state in schema; reconnect must not replay. Web jobs currently require direct SSH. Test durable polling and cancellation. |
| Concurrency | Web job manager limits active jobs per user to 10; monitoring collector uses 3 workers. | **Partial** | No general per-device conflict ordering or shared bounded executor found. Add only where operation contracts require it. |
| Monitoring / alerts | Monitoring samples, resource alerts, and dashboard SSE event feed exist. | **Existing / partial** | Collector runs only when `MONITORING_COLLECTION_ENABLED=true`; cleanup currently hardcodes 30-day monitoring and 90-day job retention. |
| Notifications | In-app dashboard events/SSE exist. | **Partial** | No email notification pipeline or owner notification preferences identified. |
| Retention | Ephemeral downloads have cleanup; monitoring and jobs use hardcoded TTLs. | **Partial** | No per-data-class retention settings; audit/secret records need explicit preservation rules. |
| OpenAPI 3.1 | No OpenAPI/Swagger specification or generator found. | **Missing** | Inventory REST routes and create contract coverage after route ownership/auth behavior is stabilized. |
| UI | Next.js App Router now has dashboard, login, registration, and design-system pages; shared workspace components. | **Partial** | Registration page reflects open/invite_only/closed API status. MCP workbench, notifications settings, and full audit/approval workspace remain future work. Existing dashboard represents hybrid channels in one device. |
| DEV / Production boundary | DEV services and domain are separate from production. | **Operational constraint** | Continue only on DEV; no production service/domain/data changes. |

## Authentication and ownership flow

1. Browser login verifies email/password against `users` and creates a `web_sessions` row keyed by a hash of a random cookie.
2. `webSessionGuard` verifies that the cookie maps to an unexpired session.
3. The web session guard now attaches the authenticated user ID to request context; `localUserID()` first uses that request-scoped identity and retains the configured account lookup only for internal/background contexts.
4. REST list handlers for hosts, MCP tokens, approvals, and jobs are covered by PostgreSQL two-user isolation tests. MCP token/approval management is available to any authenticated individual and remains scoped to that individual.
5. Registration defaults to open; invite_only uses a shared environment-managed code and closed disables new accounts. SMTP requires STARTTLS and never exposes credentials through the settings endpoint.
6. MCP uses a separate token identity and resolves `user_id` from the token hash; Agent endpoints authenticate using a per-device bearer token.

## Baseline verification

- `cd services/api && go test ./...`: PASS across all API packages.
- `cd apps/web && npm run test`: PASS, 51 tests, 0 failures. Node emitted non-fatal MODULE_TYPELESS_PACKAGE_JSON warnings.
- During discovery, no code, migration, service, or production behavior changed. The subsequent ownership task changed only DEV source code and tests.

## Recommended execution order

1. Fix request-scoped REST ownership and add two-user isolation tests before opening registration.
2. Add registration-mode configuration and SMTP with safe defaults and integration tests.
3. Complete explicit capability-aware Agent/SSH dispatch and durable operation semantics.
4. Audit every MCP tool for scope/policy/approval/owner checks; harden secret handling and audit.
5. Add missing device/MCP UX, OpenAPI 3.1, notifications, retention configuration, and monitoring.
6. Run full DEV end-to-end tests with two distinct user accounts and a real hybrid Device.
