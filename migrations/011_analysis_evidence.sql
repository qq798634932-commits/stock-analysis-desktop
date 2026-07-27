CREATE TABLE IF NOT EXISTS analysis_evidence_cache (
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  dimension TEXT NOT NULL,
  status TEXT NOT NULL,
  source TEXT NOT NULL,
  data_time TEXT,
  fetched_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  last_error TEXT,
  PRIMARY KEY (asset_id, dimension)
);

CREATE INDEX IF NOT EXISTS idx_analysis_evidence_cache_expiry
  ON analysis_evidence_cache(expires_at);

CREATE TABLE IF NOT EXISTS provider_security_mappings (
  provider TEXT NOT NULL,
  security_code TEXT NOT NULL,
  external_id TEXT NOT NULL,
  fetched_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  PRIMARY KEY (provider, security_code)
);
