CREATE TABLE IF NOT EXISTS resource_alert_events (
  id BIGSERIAL PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  host_id UUID NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
  alert_key TEXT NOT NULL CHECK (alert_key IN ('memory','disk','load')),
  metric TEXT NOT NULL,
  severity TEXT NOT NULL CHECK (severity IN ('warning','critical')),
  value DOUBLE PRECISION NOT NULL,
  threshold DOUBLE PRECISION NOT NULL,
  message TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('active','resolved')),
  first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  resolved_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS resource_alert_events_user_seen_idx
  ON resource_alert_events(user_id, last_seen_at DESC);
CREATE INDEX IF NOT EXISTS resource_alert_events_host_status_idx
  ON resource_alert_events(host_id, status, last_seen_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS resource_alert_events_one_active_idx
  ON resource_alert_events(host_id, alert_key) WHERE status = 'active';
