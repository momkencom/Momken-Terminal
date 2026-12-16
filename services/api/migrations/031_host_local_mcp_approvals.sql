-- Host-local MCP approvals are bound to an owner/token/operation, not a device.
ALTER TABLE mcp_approvals ALTER COLUMN host_id DROP NOT NULL;
