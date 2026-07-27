CREATE TABLE IF NOT EXISTS asset_catalog_rejections (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source TEXT NOT NULL,
  code TEXT,
  name TEXT,
  exchange TEXT,
  market TEXT,
  reason TEXT NOT NULL,
  rejected_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_asset_catalog_rejections_time
  ON asset_catalog_rejections(rejected_at DESC);

ALTER TABLE research_items ADD COLUMN event_type TEXT NOT NULL DEFAULT '其他';
ALTER TABLE research_items ADD COLUMN relevance INTEGER NOT NULL DEFAULT 0;
ALTER TABLE research_items ADD COLUMN dedup_key TEXT;

CREATE INDEX IF NOT EXISTS idx_research_items_asset_relevance
  ON research_items(asset_id, relevance DESC, published_at DESC);

CREATE TABLE IF NOT EXISTS analysis_snapshots (
  id TEXT PRIMARY KEY,
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  trading_day TEXT NOT NULL,
  score REAL,
  coverage_percent REAL NOT NULL,
  trend TEXT NOT NULL,
  scoring_version TEXT NOT NULL,
  source TEXT NOT NULL,
  created_at TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  UNIQUE(asset_id, trading_day, scoring_version)
);

CREATE INDEX IF NOT EXISTS idx_analysis_snapshots_asset_day
  ON analysis_snapshots(asset_id, trading_day DESC);

-- Remove only invalid, unreferenced A-share catalog rows. User-owned ledger
-- references are deliberately protected and must be reviewed manually.
DELETE FROM assets
WHERE market='A股'
  AND (
    length(code) <> 6
    OR code GLOB '*[^0-9]*'
    OR NOT (
      (exchange='SH' AND (substr(code,1,2)='60' OR substr(code,1,2)='68'))
      OR (exchange='SZ' AND (substr(code,1,2)='00' OR substr(code,1,2)='30'))
      OR (exchange='BJ' AND (substr(code,1,1)='4' OR substr(code,1,1)='8' OR substr(code,1,2)='92'))
    )
    OR id <> code || '.' || exchange
  )
  AND NOT EXISTS (SELECT 1 FROM watchlist_items WHERE asset_id=assets.id)
  AND NOT EXISTS (SELECT 1 FROM positions WHERE asset_id=assets.id)
  AND NOT EXISTS (SELECT 1 FROM transactions WHERE asset_id=assets.id)
  AND NOT EXISTS (SELECT 1 FROM corporate_actions WHERE asset_id=assets.id)
  AND NOT EXISTS (SELECT 1 FROM account_transfers WHERE asset_id=assets.id)
  AND NOT EXISTS (SELECT 1 FROM alert_rules WHERE asset_id=assets.id);
