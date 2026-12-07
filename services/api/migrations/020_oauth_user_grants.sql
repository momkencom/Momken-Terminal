CREATE TABLE IF NOT EXISTS oauth_user_grants (
  family_id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  client_id TEXT NOT NULL REFERENCES oauth_clients(client_id) ON DELETE CASCADE,
  scopes TEXT[] NOT NULL DEFAULT ARRAY['read']::TEXT[],
  host_ids UUID[] NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  revoked_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS oauth_user_grants_user_client_idx
  ON oauth_user_grants(user_id, client_id, created_at DESC);

-- Preserve existing offline-access grants when introducing the unified grant ledger.
INSERT INTO oauth_user_grants(family_id,user_id,client_id,scopes,host_ids,created_at,revoked_at)
SELECT family_id,user_id,client_id,scopes,host_ids,created_at,revoked_at
FROM oauth_refresh_tokens
ON CONFLICT (family_id) DO NOTHING;

-- Keep the client identity on access tokens as well, including grants without offline_access.
ALTER TABLE mcp_tokens
  ADD COLUMN IF NOT EXISTS oauth_client_id TEXT REFERENCES oauth_clients(client_id) ON DELETE SET NULL;

-- Backfill legacy access-only grants when the historical short client label is unambiguous.
UPDATE mcp_tokens m
SET oauth_client_id = c.client_id
FROM oauth_clients c
WHERE m.oauth_client_id IS NULL
  AND m.name = 'OAuth client ' || left(c.client_id, 8)
  AND (SELECT count(*) FROM oauth_clients c2 WHERE left(c2.client_id, 8) = left(c.client_id, 8)) = 1;

INSERT INTO oauth_user_grants(family_id,user_id,client_id,scopes,host_ids,created_at,revoked_at)
SELECT DISTINCT ON (m.oauth_family_id)
  m.oauth_family_id,m.user_id,m.oauth_client_id,m.scopes,COALESCE(h.host_ids,'{}'::uuid[]),m.created_at,m.revoked_at
FROM mcp_tokens m
LEFT JOIN LATERAL (
  SELECT array_agg(th.host_id) AS host_ids FROM mcp_token_hosts th WHERE th.token_id=m.id
) h ON true
WHERE m.oauth_family_id IS NOT NULL AND m.oauth_client_id IS NOT NULL
ORDER BY m.oauth_family_id,m.created_at DESC
ON CONFLICT (family_id) DO NOTHING;
