ALTER TABLE agent_commands
  DROP CONSTRAINT IF EXISTS agent_commands_task_kind_check;
ALTER TABLE agent_commands
  ADD CONSTRAINT agent_commands_task_kind_check CHECK (task_kind IN ('exec','fs_list','fs_read','fs_write','fs_mkdir','fs_delete','fs_rename','fs_upload','fs_download','terminal_open','job_exec'));
