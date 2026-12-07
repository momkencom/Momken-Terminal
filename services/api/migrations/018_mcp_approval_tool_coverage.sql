DO $$
DECLARE constraint_name text;
BEGIN
  SELECT c.conname INTO constraint_name
  FROM pg_constraint c JOIN pg_class t ON t.oid = c.conrelid
  WHERE t.relname = 'mcp_approvals' AND c.contype = 'c'
    AND pg_get_constraintdef(c.oid) ILIKE '%tool%';
  IF constraint_name IS NOT NULL THEN
    EXECUTE format('ALTER TABLE mcp_approvals DROP CONSTRAINT %I', constraint_name);
  END IF;
END $$;

ALTER TABLE mcp_approvals ADD CONSTRAINT mcp_approvals_tool_check CHECK (tool IN (
  'write_file', 'run_command', 'upload_file', 'sftp_write', 'sftp_delete',
  'sftp_rename', 'sftp_mkdir', 'docker_container_action', 'systemd_service_action',
  'terminal_session_open', 'terminal_session_write', 'terminal_session_resize',
  'terminal_session_close', 'terminal_tunnel_create', 'terminal_tunnel_close',
  'ssh_key_install', 'host_key_trust', 'host_key_untrust', 'agent_revoke', 'host_delete'
));
