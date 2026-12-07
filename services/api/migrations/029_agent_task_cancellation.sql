ALTER TABLE agent_commands
  DROP CONSTRAINT IF EXISTS agent_commands_state_check;
ALTER TABLE agent_commands
  ADD CONSTRAINT agent_commands_state_check CHECK (state IN ('queued','running','completed','failed','expired','cancel_requested','cancelled'));
