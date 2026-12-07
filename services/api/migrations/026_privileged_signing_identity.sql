-- Stable per-device opaque identity used to bind privileged request envelopes.
-- It is not a device secret or public key; it prevents cross-device envelope reuse.
ALTER TABLE privileged_device_policies
  ADD COLUMN IF NOT EXISTS device_key_id TEXT NOT NULL DEFAULT ('device-' || gen_random_uuid()::text);

CREATE UNIQUE INDEX IF NOT EXISTS privileged_device_policies_device_key_id_idx
  ON privileged_device_policies(device_key_id);
