ALTER TABLE mcp_tokens
  ADD COLUMN IF NOT EXISTS host_restrictions_enabled BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS require_approval BOOLEAN NOT NULL DEFAULT TRUE,
  ADD COLUMN IF NOT EXISTS allowed_paths TEXT[] NOT NULL DEFAULT '{}',
  ADD COLUMN IF NOT EXISTS path_restrictions_enabled BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS allowed_commands TEXT[] NOT NULL DEFAULT '{}',
  ADD COLUMN IF NOT EXISTS command_restrictions_enabled BOOLEAN NOT NULL DEFAULT FALSE;

-- Existing tokens retain their current host access; newly created tokens are restricted.
ALTER TABLE mcp_tokens ALTER COLUMN host_restrictions_enabled SET DEFAULT TRUE;

CREATE TABLE IF NOT EXISTS mcp_token_hosts (
  token_id UUID NOT NULL REFERENCES mcp_tokens(id) ON DELETE CASCADE,
  host_id UUID NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (token_id, host_id)
);
CREATE INDEX IF NOT EXISTS mcp_token_hosts_host_idx ON mcp_token_hosts(host_id);

CREATE TABLE IF NOT EXISTS mcp_approvals (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_id UUID NOT NULL REFERENCES mcp_tokens(id) ON DELETE CASCADE,
  host_id UUID NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  tool TEXT NOT NULL CHECK (tool IN ('write_file', 'run_command')),
  payload_sha256 BYTEA NOT NULL CHECK (octet_length(payload_sha256) = 32),
  payload_summary JSONB NOT NULL DEFAULT '{}'::jsonb,
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'consumed', 'expired')),
  requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  expires_at TIMESTAMPTZ NOT NULL,
  decided_at TIMESTAMPTZ,
  consumed_at TIMESTAMPTZ,
  decision_note TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS mcp_approvals_pending_idx
  ON mcp_approvals(user_id, requested_at DESC) WHERE status = 'pending';
