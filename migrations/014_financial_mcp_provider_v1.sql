CREATE TABLE IF NOT EXISTS mcp_providers (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  mcp_url TEXT NOT NULL,
  oauth_issuer TEXT,
  authorization_endpoint TEXT,
  token_endpoint TEXT,
  registration_endpoint TEXT,
  client_id TEXT,
  redirect_uri TEXT,
  scope TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1,
  connected_at TEXT,
  token_expires_at TEXT,
  last_status TEXT NOT NULL DEFAULT 'disconnected',
  last_error TEXT,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS mcp_oauth_sessions (
  state TEXT PRIMARY KEY,
  provider_id TEXT NOT NULL REFERENCES mcp_providers(id) ON DELETE CASCADE,
  code_verifier TEXT NOT NULL,
  redirect_uri TEXT NOT NULL,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_mcp_oauth_sessions_expiry
  ON mcp_oauth_sessions(expires_at);

CREATE TABLE IF NOT EXISTS mcp_response_cache (
  provider_id TEXT NOT NULL REFERENCES mcp_providers(id) ON DELETE CASCADE,
  operation TEXT NOT NULL,
  cache_key TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  source_data_time TEXT,
  fetched_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  PRIMARY KEY (provider_id, operation, cache_key)
);

CREATE INDEX IF NOT EXISTS idx_mcp_response_cache_expiry
  ON mcp_response_cache(expires_at);

CREATE TABLE IF NOT EXISTS canonical_facts (
  asset_id TEXT NOT NULL,
  operation TEXT NOT NULL,
  fact_key TEXT NOT NULL,
  fact_value TEXT NOT NULL,
  normalized_value TEXT NOT NULL,
  data_time TEXT,
  conflict INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (asset_id, operation, fact_key)
);

CREATE TABLE IF NOT EXISTS canonical_fact_sources (
  asset_id TEXT NOT NULL,
  operation TEXT NOT NULL,
  fact_key TEXT NOT NULL,
  provider_id TEXT NOT NULL,
  fact_value TEXT NOT NULL,
  normalized_value TEXT NOT NULL,
  data_time TEXT,
  fetched_at TEXT NOT NULL,
  PRIMARY KEY (asset_id, operation, fact_key, provider_id),
  FOREIGN KEY (asset_id, operation, fact_key)
    REFERENCES canonical_facts(asset_id, operation, fact_key) ON DELETE CASCADE
);

INSERT INTO mcp_providers(id, name, mcp_url, oauth_issuer, scope, enabled, last_status, updated_at)
VALUES
  ('westock_mcp', '腾讯自选股 MCP', 'https://stockbuddy.qq.com/cgi/cgi-bin/openai/mcp/mcp', 'https://stockbuddy.qq.com', 'read', 1, 'disconnected', datetime('now')),
  ('tdx_mcp', '通达信 MCP', 'https://txmcp.tdx.com.cn:3001/txmcp', 'https://auth.tdx.com.cn', 'mcp.read', 1, 'disconnected', datetime('now'))
ON CONFLICT(id) DO UPDATE SET
  name=excluded.name,
  mcp_url=excluded.mcp_url,
  oauth_issuer=excluded.oauth_issuer,
  scope=excluded.scope,
  updated_at=excluded.updated_at;

DELETE FROM mcp_oauth_sessions WHERE expires_at < datetime('now');
