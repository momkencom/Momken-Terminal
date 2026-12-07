CREATE TABLE IF NOT EXISTS secrets (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  secret_type TEXT NOT NULL,
  scope TEXT NOT NULL,
  scope_ref TEXT NOT NULL DEFAULT '',
  environment TEXT NOT NULL DEFAULT '',
  ciphertext TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
  expires_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT secrets_name_length CHECK (char_length(name) BETWEEN 1 AND 128),
  CONSTRAINT secrets_scope_check CHECK (scope IN ('global','project','environment','device','job')),
  CONSTRAINT secrets_environment_check CHECK (environment IN ('','development','staging','production'))
);

CREATE UNIQUE INDEX IF NOT EXISTS secrets_owner_scope_name_idx
  ON secrets(user_id, scope, scope_ref, environment, name);
CREATE INDEX IF NOT EXISTS secrets_owner_updated_idx
  ON secrets(user_id, updated_at DESC);
