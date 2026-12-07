# ADR 0002: One Device Identity with Agent-Primary and SSH-Fallback Channels

- **Status:** Accepted
- **Date:** 2026-12-02

## Context

A server may be reachable through both the Momken Terminal Agent and SSH. Treating these paths as separate devices duplicates inventory, permissions, history, monitoring, and MCP access. Agent and SSH also expose different capabilities, so one fixed transport cannot satisfy every operation.

The repository already contains a hybrid connection type and PostgreSQL coverage for one host identity linked to an Agent enrollment. This decision formalizes and extends that model.

## Decision

- A physical or logical remote computer has one Device identity owned by one user.
- Agent and SSH are connection channels belonging to that Device, never separate Device records.
- Agent is the preferred channel.
- Select a channel per requested capability: use Agent when online and capable; otherwise use SSH when SSH supports the capability and policy permits it.
- A unified capability registry describes support and limitations by channel.
- MCP tool names and input/output contracts remain transport-independent and stable.
- Results record the actual channel, fallback reason, duration, and structured outcome.
- If neither channel can safely perform the operation, return a typed unsupported/unavailable error; do not silently weaken security.
- Reconnection may resume observation of a durable operation, but must never automatically replay a write or command whose completion is uncertain.

## Consequences

- Device identity, ownership, policy, and audit history remain stable across channel changes.
- Capability discovery must distinguish channel availability from capability support.
- Agent and SSH adapters may differ internally but must satisfy shared operation contracts.
- Tests cover Agent preference, capability-aware SSH fallback, both-channel outage, policy enforcement on both paths, and no duplicate execution after reconnect.

## Alternatives considered

1. Separate Agent and SSH devices: rejected because identity and history become fragmented.
2. Agent-only: rejected because SSH fallback is required.
3. SSH-only: rejected because Agent is the preferred channel.
4. Blind fallback for every tool: rejected because capability and policy checks are per operation.
