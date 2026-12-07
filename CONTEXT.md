# Momken Terminal — Domain Glossary

This file defines product language only, not implementation details.

## User
An individual who owns a private Momken Terminal account and controls the resources attached to it.

## Account
The authenticated identity of one individual. It is not an organization, team, tenant, or shared workspace.

## Device
A remote computer or server registered by one user. All connection channels to the same physical or logical computer belong to one Device identity.

## Agent
Momken Terminal software running on a Device and providing the preferred authenticated control channel.

## SSH channel
The SSH-based connection path to a Device. For a hybrid Device it is an alternate channel, not a second Device.

## Hybrid Device
One Device identity reachable through Agent and SSH. Agent is preferred; SSH is used when Agent is unavailable or cannot perform a requested capability.

## Capability
A named operation a Device/channel can perform, such as reading files, writing files, running commands, or collecting metrics.

## MCP Tool
A stable client-facing operation exposed through the Model Context Protocol, independent of the underlying transport.

## Policy
The user's rules governing which capabilities and operations are permitted for a Device, including whether approval is required.

## Approval
A time-limited, single-use authorization by the owning user for a specific sensitive operation and its exact payload.

## Operation
A bounded unit of work requested against a Device. Operations may be synchronous or asynchronous and have an observable lifecycle.

## Audit Event
A protected record of who initiated an operation, which Device and tool were involved, the decision and outcome, and safe diagnostic metadata. It must not expose credentials or secret-bearing content.

## Personal ownership
Every user-visible resource belongs to one individual account and is inaccessible to other users unless a future, separately approved sharing feature is designed.
