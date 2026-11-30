ALTER TABLE agent_commands
  ADD COLUMN IF NOT EXISTS task_kind TEXT NOT NULL DEFAULT 'exec',
  ADD COLUMN IF NOT EXISTS payload JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE agent_commands
  DROP CONSTRAINT IF EXISTS agent_commands_task_kind_check;
ALTER TABLE agent_commands
  ADD CONSTRAINT agent_commands_task_kind_check CHECK (task_kind IN ('exec','fs_list','fs_read','fs_write','fs_mkdir','fs_delete','fs_rename','fs_upload','fs_download'));
