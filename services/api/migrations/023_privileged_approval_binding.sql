-- Extend the existing owner approval lifecycle without changing legacy MCP approvals.
-- token_id is the actor identity; privileged fields are NULL for all legacy rows.
ALTER TABLE mcp_approvals
  ADD COLUMN IF NOT EXISTS privileged_operation TEXT,
  ADD COLUMN IF NOT EXISTS privileged_arguments_sha256 BYTEA,
  ADD COLUMN IF NOT EXISTS privileged_policy_version BIGINT;

ALTER TABLE mcp_approvals
  DROP CONSTRAINT IF EXISTS mcp_approvals_privileged_binding_check;

ALTER TABLE mcp_approvals
  ADD CONSTRAINT mcp_approvals_privileged_binding_check CHECK (
    (
      privileged_operation IS NULL
      AND privileged_arguments_sha256 IS NULL
      AND privileged_policy_version IS NULL
    )
    OR
    (
      privileged_operation IS NOT NULL
      AND privileged_operation = tool
      AND privileged_arguments_sha256 IS NOT NULL
      AND octet_length(privileged_arguments_sha256) = 32
      AND privileged_policy_version IS NOT NULL
      AND privileged_policy_version > 0
    )
  );

ALTER TABLE mcp_approvals
  DROP CONSTRAINT IF EXISTS mcp_approvals_tool_check;

ALTER TABLE mcp_approvals
  ADD CONSTRAINT mcp_approvals_tool_check CHECK (tool IN (
    'write_file', 'run_command', 'upload_file', 'sftp_write', 'sftp_delete',
    'sftp_rename', 'sftp_mkdir', 'docker_container_action', 'systemd_service_action',
    'terminal_session_open', 'terminal_session_write', 'terminal_session_resize',
    'terminal_session_close', 'terminal_tunnel_create', 'terminal_tunnel_close',
    'ssh_key_install', 'host_key_trust', 'host_key_untrust', 'agent_revoke', 'host_delete',
    'agent.status.inspect', 'agent.origin.validate', 'systemd.unit.restart', 'agent.config.update'
  ));

CREATE INDEX IF NOT EXISTS mcp_approvals_privileged_binding_idx
  ON mcp_approvals(id, user_id, host_id, token_id, privileged_operation, privileged_policy_version)
  WHERE privileged_operation IS NOT NULL AND status = 'approved';
