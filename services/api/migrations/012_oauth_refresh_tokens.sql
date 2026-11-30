ALTER TABLE mcp_tokens ADD COLUMN IF NOT EXISTS oauth_family_id UUID;

CREATE TABLE IF NOT EXISTS oauth_refresh_tokens (
  token_hash BYTEA PRIMARY KEY CHECK (octet_length(token_hash) = 32),
  family_id UUID NOT NULL,
  client_id TEXT NOT NULL REFERENCES oauth_clients(client_id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  scopes TEXT[] NOT NULL DEFAULT ARRAY['read']::TEXT[],
  resource_uri TEXT NOT NULL,
  host_ids UUID[] NOT NULL DEFAULT '{}',
  expires_at TIMESTAMPTZ NOT NULL,
  used_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS oauth_refresh_tokens_family_idx ON oauth_refresh_tokens(family_id);
CREATE INDEX IF NOT EXISTS oauth_refresh_tokens_expiry_idx ON oauth_refresh_tokens(expires_at);
CREATE INDEX IF NOT EXISTS mcp_tokens_oauth_family_idx ON mcp_tokens(oauth_family_id) WHERE oauth_family_id IS NOT NULL;
