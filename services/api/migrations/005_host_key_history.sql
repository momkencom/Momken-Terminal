CREATE TABLE IF NOT EXISTS host_key_history (
  id BIGSERIAL PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  host_id UUID NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  action TEXT NOT NULL CHECK (action IN ('trusted', 'rotated', 'untrusted')),
  previous_fingerprint TEXT,
  current_fingerprint TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS host_key_history_host_time_idx ON host_key_history(user_id, host_id, created_at DESC);
