CREATE TABLE IF NOT EXISTS corporate_actions (
  id TEXT PRIMARY KEY,
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  action_type TEXT NOT NULL CHECK (action_type IN ('dividend', 'split')),
  action_date TEXT NOT NULL,
  cash_per_share REAL NOT NULL DEFAULT 0,
  tax_amount REAL NOT NULL DEFAULT 0,
  split_ratio REAL NOT NULL DEFAULT 1,
  note TEXT,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_corporate_actions_asset_date ON corporate_actions(asset_id, action_date, id);
