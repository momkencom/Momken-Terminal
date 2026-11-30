ALTER TABLE oauth_authorization_codes ADD COLUMN IF NOT EXISTS host_ids UUID[] NOT NULL DEFAULT '{}';
