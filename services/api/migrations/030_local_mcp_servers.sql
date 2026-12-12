-- Local MCP server definitions are owner-scoped. Environment values are encrypted
-- by the API before storage; this table never stores plaintext secrets.
CREATE TABLE IF NOT EXISTS local_mcp_servers (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  target TEXT NOT NULL CHECK (target IN ('device','terminal_host')),
  host_id UUID REFERENCES hosts(id) ON DELETE CASCADE,
  transport TEXT NOT NULL DEFAULT 'stdio' CHECK (transport = 'stdio'),
  command TEXT NOT NULL,
  args_ciphertext TEXT NOT NULL,
  working_directory TEXT NOT NULL DEFAULT '',
  environment_ciphertext TEXT NOT NULL DEFAULT '',
  enabled BOOLEAN NOT NULL DEFAULT FALSE,
  approval_required BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT local_mcp_target_host_binding CHECK (
    (target = 'device' AND host_id IS NOT NULL) OR
    (target = 'terminal_host' AND host_id IS NULL)
  ),
  CONSTRAINT local_mcp_name_length CHECK (char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT local_mcp_command_length CHECK (char_length(command) BETWEEN 1 AND 4096),
  CONSTRAINT local_mcp_description_length CHECK (char_length(description) <= 1000)
);

CREATE UNIQUE INDEX IF NOT EXISTS local_mcp_servers_owner_name_idx
  ON local_mcp_servers(owner_user_id, lower(name));
CREATE INDEX IF NOT EXISTS local_mcp_servers_owner_target_idx
  ON local_mcp_servers(owner_user_id, target, enabled);
CREATE INDEX IF NOT EXISTS local_mcp_servers_host_idx
  ON local_mcp_servers(host_id) WHERE host_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS local_mcp_server_runtime (
  server_id UUID PRIMARY KEY REFERENCES local_mcp_servers(id) ON DELETE CASCADE,
  state TEXT NOT NULL DEFAULT 'stopped'
    CHECK (state IN ('stopped','starting','running','degraded','failed','unknown')),
  last_seen_at TIMESTAMPTZ,
  last_started_at TIMESTAMPTZ,
  last_error_code TEXT NOT NULL DEFAULT '',
  protocol_version TEXT NOT NULL DEFAULT '',
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS local_mcp_server_tools (
  server_id UUID NOT NULL REFERENCES local_mcp_servers(id) ON DELETE CASCADE,
  tool_name TEXT NOT NULL,
  tool_description TEXT NOT NULL DEFAULT '',
  input_schema JSONB NOT NULL DEFAULT '{}'::jsonb
    CHECK (jsonb_typeof(input_schema) = 'object'),
  enabled BOOLEAN NOT NULL DEFAULT FALSE,
  discovered_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (server_id, tool_name),
  CONSTRAINT local_mcp_tool_name_length CHECK (char_length(tool_name) BETWEEN 1 AND 256),
  CONSTRAINT local_mcp_tool_description_length CHECK (char_length(tool_description) <= 4096)
);

-- Agent tasks are typed; the Agent must never interpret these task kinds as shell commands.
ALTER TABLE agent_commands
  DROP CONSTRAINT IF EXISTS agent_commands_task_kind_check;
ALTER TABLE agent_commands
  ADD CONSTRAINT agent_commands_task_kind_check CHECK (task_kind IN (
    'exec','fs_list','fs_read','fs_write','fs_mkdir','fs_delete','fs_rename',
    'fs_upload','fs_download','terminal_open','job_exec',
    'local_mcp_start','local_mcp_stop','local_mcp_health',
    'local_mcp_discover','local_mcp_call'
  ));

-- Local MCP invocations use the existing exact-operation human approval lifecycle.
ALTER TABLE mcp_approvals
  DROP CONSTRAINT IF EXISTS mcp_approvals_tool_check;
ALTER TABLE mcp_approvals
  ADD CONSTRAINT mcp_approvals_tool_check CHECK (tool IN (
    'write_file', 'run_command', 'upload_file', 'sftp_write', 'sftp_delete',
    'sftp_rename', 'sftp_mkdir', 'docker_container_action', 'systemd_service_action',
    'terminal_session_open', 'terminal_session_write', 'terminal_session_resize',
    'terminal_session_close', 'terminal_tunnel_create', 'terminal_tunnel_close',
    'ssh_key_install', 'host_key_trust', 'host_key_untrust', 'agent_revoke', 'host_delete',
    'agent.status.inspect', 'agent.origin.validate', 'systemd.unit.restart', 'agent.config.update',
    'local_mcp_tool_call'
  ));
