-- External remote MCP integrations are distinct from local stdio servers.
-- Connections are disabled until a verified provider adapter completes a handshake.
CREATE TABLE IF NOT EXISTS mcp_external_integrations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider_key TEXT NOT NULL,
  display_name TEXT NOT NULL,
  endpoint_url TEXT NOT NULL,
  transport TEXT NOT NULL DEFAULT 'streamable_http'
    CHECK (transport = 'streamable_http'),
  auth_mode TEXT NOT NULL DEFAULT 'none'
    CHECK (auth_mode IN ('none','bearer','oauth2')),
  credentials_ciphertext TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT 'needs_configuration'
    CHECK (state IN ('needs_configuration','disabled','connected','error','revoked')),
  last_handshake_at TIMESTAMPTZ,
  last_error_code TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT mcp_external_provider_key_length CHECK (char_length(provider_key) BETWEEN 1 AND 80),
  CONSTRAINT mcp_external_display_name_length CHECK (char_length(display_name) BETWEEN 1 AND 120),
  CONSTRAINT mcp_external_endpoint_length CHECK (char_length(endpoint_url) BETWEEN 1 AND 2048),
  CONSTRAINT mcp_external_credentials_length CHECK (char_length(credentials_ciphertext) <= 32768),
  CONSTRAINT mcp_external_error_code_length CHECK (char_length(last_error_code) <= 120)
);

CREATE INDEX IF NOT EXISTS mcp_external_integrations_owner_idx
  ON mcp_external_integrations(owner_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS mcp_external_integrations_state_idx
  ON mcp_external_integrations(owner_user_id, state);

CREATE TABLE IF NOT EXISTS mcp_external_integration_tools (
  integration_id UUID NOT NULL REFERENCES mcp_external_integrations(id) ON DELETE CASCADE,
  tool_name TEXT NOT NULL,
  tool_description TEXT NOT NULL DEFAULT '',
  input_schema JSONB NOT NULL DEFAULT '{}'::jsonb
    CHECK (jsonb_typeof(input_schema) = 'object'),
  enabled BOOLEAN NOT NULL DEFAULT FALSE,
  discovered_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (integration_id, tool_name),
  CONSTRAINT mcp_external_tool_name_length CHECK (char_length(tool_name) BETWEEN 1 AND 256),
  CONSTRAINT mcp_external_tool_description_length CHECK (char_length(tool_description) <= 4096)
);

CREATE INDEX IF NOT EXISTS mcp_external_tools_enabled_idx
  ON mcp_external_integration_tools(integration_id, enabled);
