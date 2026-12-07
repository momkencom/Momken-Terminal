CREATE TABLE IF NOT EXISTS privileged_device_policies (
  host_id UUID PRIMARY KEY REFERENCES hosts(id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  enabled BOOLEAN NOT NULL DEFAULT FALSE,
  read_only_enabled BOOLEAN NOT NULL DEFAULT FALSE,
  allowed_operations TEXT[] NOT NULL DEFAULT '{}',
  policy_version BIGINT NOT NULL DEFAULT 1 CHECK (policy_version > 0),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (enabled OR (read_only_enabled = FALSE AND cardinality(allowed_operations) = 0)),
  CHECK (allowed_operations <@ ARRAY['systemd.unit.restart','agent.config.update']::TEXT[]),
  UNIQUE (user_id, host_id)
);
CREATE INDEX IF NOT EXISTS privileged_device_policies_user_idx
  ON privileged_device_policies(user_id, updated_at DESC);
