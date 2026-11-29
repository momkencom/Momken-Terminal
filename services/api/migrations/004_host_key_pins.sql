ALTER TABLE hosts ADD COLUMN IF NOT EXISTS trusted_host_key BYTEA;
ALTER TABLE hosts ADD COLUMN IF NOT EXISTS trusted_host_key_fingerprint TEXT;
ALTER TABLE hosts ADD COLUMN IF NOT EXISTS host_key_trusted_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS hosts_host_key_trusted_idx ON hosts(user_id, host_key_trusted_at);
