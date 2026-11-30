CREATE TABLE IF NOT EXISTS ephemeral_download_links (
  token_hash TEXT PRIMARY KEY CHECK (char_length(token_hash) = 64),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  host_id UUID NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  file_path TEXT NOT NULL,
  file_name TEXT NOT NULL,
  file_size BIGINT NOT NULL CHECK (file_size >= 0 AND file_size <= 26214400),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ,
  CHECK (expires_at > created_at)
);
CREATE INDEX IF NOT EXISTS ephemeral_download_links_expiry_idx
  ON ephemeral_download_links(expires_at);
