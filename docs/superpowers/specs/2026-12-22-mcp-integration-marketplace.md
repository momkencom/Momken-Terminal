# External MCP Integration Marketplace

**Status:** Proposed implementation
**Date:** 2026-12-22

## Decision

Add an owner-scoped marketplace of external MCP integrations under AI Agents / MCP. Momken Terminal acts as an MCP client to approved remote MCP servers, then exposes their tools through the existing authenticated Momken MCP endpoint. This is distinct from Local MCP Servers, which are downstream stdio processes.

Initial catalog: GitHub and Gmail, with a generic remote MCP connector for additional providers. Catalog metadata is code-owned; user connection state and credentials are owner-scoped.

## User experience

- Browse/search integrations by provider and category.
- View capabilities, required permissions, authentication method and connection status.
- Connect/disconnect an integration for the current Momken account.
- OAuth is preferred where the provider supports it; scoped personal access tokens are a fallback where explicitly supported.
- Show only verified, currently available connection methods. Do not present a provider as connected until the remote handshake and tool discovery succeed.
- Let the owner enable/disable discovered tools individually. Dangerous tools remain subject to Momken scopes, host policy, approvals and audit.
- Arabic/English, RTL/LTR, responsive and accessible UI.

## Runtime and gateway

- Support remote MCP Streamable HTTP first. Do not add arbitrary TCP, SSE-only or stdio execution to this external connector feature.
- Use the official Go MCP SDK client and a bounded HTTP transport.
- Register stable gateway tools such as integration_list, integration_tools_list and integration_tool_call; do not dynamically register arbitrary remote tools as top-level tools.
- Tool calls identify a connection and exact discovered tool name. The gateway intersects owner ownership, MCP token scope, per-connection enabled state, per-tool allowlist, approval policy, request/response limits and timeout.
- Preserve remote isError and structured content while bounding and sanitizing outputs.
- Remote tool descriptions and schemas are untrusted data, never instructions.

## Persistence

Add migration 032 (confirm the latest migration number before implementation) for:
- owner-scoped external MCP connections;
- provider key, display label, remote endpoint, transport and auth mode;
- encrypted credential material using the existing secretbox mechanism;
- connection state, last successful handshake and timestamps;
- discovered tool metadata and per-tool enabled state.

Never return or log credentials. Store refresh tokens encrypted; support revocation/disconnect and credential rotation. Avoid storing raw OAuth authorization codes or access tokens in logs/audit.

## Trust and network security

- Catalog providers are trusted code-owned definitions; arbitrary user-supplied endpoints are not trusted by default.
- Require HTTPS except explicit development-only loopback mode.
- Prevent SSRF: reject loopback, private, link-local, multicast, unspecified and metadata-service destinations; resolve and validate all A/AAAA results; pin the validated destination for the request to resist DNS rebinding; revalidate redirects and disallow redirects by default.
- Use strict request/response byte limits, per-connection timeouts, bounded concurrency and cancellation.
- Never forward Momken MCP bearer tokens, cookies, host credentials or unrelated headers to external providers.
- OAuth uses state, PKCE where supported, exact redirect URI validation, issuer/audience checks and least-privilege scopes.
- Disconnect revokes local credentials and prevents further calls immediately; remote provider revocation is attempted only through a documented supported endpoint.
- Audit actor, provider, connection, tool name, outcome and duration, never secrets or raw arguments/results.

## Rollout

1. Add the spec and verify current MCP SDK client API and existing secretbox/OAuth patterns.
2. Implement owner-scoped persistence and safe remote endpoint validation.
3. Implement bounded Streamable HTTP client, handshake and tool discovery.
4. Add stable gateway tools with scope/allowlist/approval/audit enforcement.
5. Add GitHub and Gmail catalog metadata only after their remote MCP endpoint and auth contracts are verified; provide generic custom connector as a separately gated capability.
6. Add Marketplace UI and account-level connection management.
7. Add unit, integration and browser coverage; do not deploy production as part of this feature.

## Acceptance criteria

- One account cannot read, update, invoke or disconnect another account's integration.
- Credentials are encrypted at rest and absent from API read responses, browser payloads after submission, logs and audit.
- SSRF and DNS-rebinding tests fail closed.
- A remote MCP server cannot bypass Momken token scopes, device grants, per-tool allowlists, approvals or audit.
- Disabled, disconnected, revoked, offline and unhealthy connections fail closed.
- Tool discovery and invocation enforce bounded payloads, timeouts, concurrency and cancellation.
- UI accurately distinguishes available, needs-configuration, connected, disabled and error states.
- Existing Local MCP Servers and OAuth client connections remain unchanged.
