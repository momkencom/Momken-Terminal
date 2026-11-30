ALTER TABLE hosts
  ADD COLUMN IF NOT EXISTS connection_type TEXT NOT NULL DEFAULT 'ssh'
    CHECK (connection_type IN ('ssh', 'agent')),
  ADD COLUMN IF NOT EXISTS agent_token_hash TEXT,
  ADD COLUMN IF NOT EXISTS agent_last_seen_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS agent_version TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS hosts_agent_token_hash_idx
  ON hosts(agent_token_hash) WHERE agent_token_hash IS NOT NULL;

CREATE TABLE IF NOT EXISTS agent_enrollments (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  code_hash TEXT NOT NULL UNIQUE,
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS agent_enrollments_expiry_idx ON agent_enrollments(expires_at);

CREATE TABLE IF NOT EXISTS agent_commands (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  host_id UUID NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  command TEXT NOT NULL,
  timeout_seconds INTEGER NOT NULL DEFAULT 15 CHECK (timeout_seconds BETWEEN 1 AND 60),
  state TEXT NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','running','completed','failed','expired')),
  output TEXT NOT NULL DEFAULT '',
  exit_code INTEGER,
  error TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  started_at TIMESTAMPTZ,
  completed_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS agent_commands_queue_idx ON agent_commands(host_id,state,created_at) WHERE state='queued';
