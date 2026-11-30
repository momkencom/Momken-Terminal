CREATE TABLE IF NOT EXISTS host_monitoring_samples (
  id BIGSERIAL PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  host_id UUID NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  collected_at TIMESTAMPTZ NOT NULL,
  metrics JSONB NOT NULL,
  processes JSONB NOT NULL DEFAULT '[]'::jsonb,
  containers JSONB NOT NULL DEFAULT '[]'::jsonb,
  services JSONB NOT NULL DEFAULT '[]'::jsonb,
  warnings JSONB NOT NULL DEFAULT '[]'::jsonb
);
CREATE INDEX IF NOT EXISTS host_monitoring_samples_host_time_idx
  ON host_monitoring_samples(host_id, collected_at DESC);
CREATE INDEX IF NOT EXISTS host_monitoring_samples_user_time_idx
  ON host_monitoring_samples(user_id, collected_at DESC);

CREATE TABLE IF NOT EXISTS remote_jobs (
  id TEXT PRIMARY KEY CHECK (char_length(id) BETWEEN 1 AND 64),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  mcp_token_id UUID REFERENCES mcp_tokens(id) ON DELETE SET NULL,
  host_id UUID NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  command TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('running','stopping','finished','failed','stopped','interrupted')),
  output TEXT NOT NULL DEFAULT '',
  exit_code INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '',
  started_at TIMESTAMPTZ NOT NULL,
  finished_at TIMESTAMPTZ,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS remote_jobs_user_started_idx ON remote_jobs(user_id, started_at DESC);
CREATE INDEX IF NOT EXISTS remote_jobs_mcp_started_idx ON remote_jobs(mcp_token_id, started_at DESC) WHERE mcp_token_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS remote_jobs_host_started_idx ON remote_jobs(host_id, started_at DESC);

-- Running SSH processes cannot survive an API process restart. Keep their history,
-- but mark the interrupted execution honestly instead of presenting stale "running" state.
UPDATE remote_jobs
SET status = 'interrupted', error = 'API restarted while the job was running', finished_at = COALESCE(finished_at, now()), updated_at = now()
WHERE status IN ('running', 'stopping');

DELETE FROM host_monitoring_samples WHERE collected_at < now() - interval '30 days';
DELETE FROM remote_jobs WHERE started_at < now() - interval '90 days';

