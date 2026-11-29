ALTER TABLE hosts ADD COLUMN IF NOT EXISTS ssh_key_id UUID REFERENCES ssh_keys(id) ON DELETE RESTRICT;
ALTER TABLE hosts DROP CONSTRAINT IF EXISTS hosts_auth_type_check;
ALTER TABLE hosts ADD CONSTRAINT hosts_auth_type_check CHECK (auth_type IN ('password', 'private_key', 'agent', 'vault_key'));
CREATE INDEX IF NOT EXISTS hosts_ssh_key_idx ON hosts(ssh_key_id) WHERE ssh_key_id IS NOT NULL;
