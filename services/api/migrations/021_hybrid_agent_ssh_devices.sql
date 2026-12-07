ALTER TABLE hosts DROP CONSTRAINT IF EXISTS hosts_connection_type_check;
ALTER TABLE hosts ADD CONSTRAINT hosts_connection_type_check CHECK (connection_type IN ('ssh','agent','hybrid'));

ALTER TABLE agent_enrollments
  ADD COLUMN IF NOT EXISTS host_id UUID REFERENCES hosts(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS agent_enrollments_host_id_idx ON agent_enrollments(host_id) WHERE host_id IS NOT NULL;

ALTER TABLE terminal_sessions ADD COLUMN IF NOT EXISTS transport_type TEXT NOT NULL DEFAULT 'ssh';
ALTER TABLE terminal_sessions DROP CONSTRAINT IF EXISTS terminal_sessions_transport_type_check;
ALTER TABLE terminal_sessions ADD CONSTRAINT terminal_sessions_transport_type_check CHECK (transport_type IN ('ssh','agent'));
