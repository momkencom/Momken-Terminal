ALTER TABLE oauth_authorization_codes ADD COLUMN IF NOT EXISTS resource_uri TEXT NOT NULL DEFAULT '';
