ALTER TABLE agent_commands
  DROP CONSTRAINT IF EXISTS agent_commands_task_kind_check;
ALTER TABLE agent_commands
  ADD CONSTRAINT agent_commands_task_kind_check CHECK (task_kind IN ('exec','fs_list','fs_read','fs_write','fs_mkdir','fs_delete','fs_rename','fs_upload','fs_download','terminal_open'));

CREATE TABLE IF NOT EXISTS agent_terminal_io (
  id BIGSERIAL PRIMARY KEY,
  session_id UUID NOT NULL REFERENCES terminal_sessions(id) ON DELETE CASCADE,
  direction TEXT NOT NULL CHECK (direction IN ('input','output')),
  data TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS agent_terminal_io_session_idx ON agent_terminal_io(session_id,direction,id);
ALTER TABLE terminal_sessions
  ADD COLUMN IF NOT EXISTS cols INTEGER NOT NULL DEFAULT 120,
  ADD COLUMN IF NOT EXISTS rows INTEGER NOT NULL DEFAULT 36;
