-- Durable, per-device replay protection for signed privileged requests.
CREATE TABLE IF NOT EXISTS privileged_request_nonces (
  device_id UUID NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  nonce TEXT NOT NULL CHECK (length(nonce) BETWEEN 16 AND 128),
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (device_id, nonce)
);
CREATE INDEX IF NOT EXISTS privileged_request_nonces_expiry_idx
  ON privileged_request_nonces(expires_at);
