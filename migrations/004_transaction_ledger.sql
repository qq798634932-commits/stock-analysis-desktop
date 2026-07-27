CREATE TABLE IF NOT EXISTS position_bases (
  asset_id TEXT PRIMARY KEY REFERENCES assets(id) ON DELETE CASCADE,
  quantity REAL NOT NULL,
  cost REAL NOT NULL,
  account TEXT,
  stop_loss REAL,
  take_profit REAL,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- A manually entered position with no transaction history is the ledger's opening balance.
INSERT OR IGNORE INTO position_bases(asset_id, quantity, cost, account, stop_loss, take_profit, updated_at)
SELECT asset_id, quantity, cost, account, stop_loss, take_profit, updated_at
FROM positions
WHERE NOT EXISTS (SELECT 1 FROM transactions WHERE transactions.asset_id = positions.asset_id);
