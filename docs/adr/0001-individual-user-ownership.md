# ADR 0001: Individual Accounts and Personal Resource Ownership

- **Status:** Accepted
- **Date:** 2026-12-02

## Context

Momken Terminal is a personal infrastructure workspace. Earlier roadmap material mentioned teams, invitations, roles, and cloud collaboration. The product decision is explicit: the current product serves individual accounts only.

Organization and tenant concepts would add sharing, membership, role administration, and cross-account authorization complexity outside the approved scope.

## Decision

- Each account represents one individual user.
- Devices, Agent enrollments, MCP credentials, approvals, operations, settings, and audit history are owned by that user.
- A user can access only their own resources.
- There are no organizations, teams, memberships, invitations, organization roles, or device sharing in this scope.
- There are no user-facing Platform Admin, Organization Admin, Operator, or Viewer roles. Each user manages their own devices and policies.
- Infrastructure-level service operation is outside the end-user authorization model and must not create cross-user access in the product.
- Every API, MCP tool, background job, and database query must preserve owner-scoped authorization.

## Consequences

- Existing user_id ownership is the canonical boundary.
- Tests must prove cross-user reads and writes are denied for every new resource and operation.
- Team/cloud roadmap items are deferred and must not leak into current navigation, onboarding, or authorization.
- Any future sharing or organization feature requires a new explicit product decision and ADR.

## Alternatives considered

1. Organization-first multi-tenancy: rejected; not part of the individual-account scope.
2. Personal accounts with optional teams: rejected; optional teams still introduce membership and sharing semantics.
3. Global user roles: rejected; there are no user-facing administrative roles.
