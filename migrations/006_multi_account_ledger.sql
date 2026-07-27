CREATE TABLE IF NOT EXISTS account_positions (
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  account TEXT NOT NULL,
  quantity REAL NOT NULL,
  cost REAL NOT NULL,
  stop_loss REAL,
  take_profit REAL,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (asset_id, account)
);

CREATE TABLE IF NOT EXISTS account_position_bases (
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  account TEXT NOT NULL,
  quantity REAL NOT NULL,
  cost REAL NOT NULL,
  stop_loss REAL,
  take_profit REAL,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (asset_id, account)
);

ALTER TABLE transactions ADD COLUMN account TEXT NOT NULL DEFAULT '默认账户';

UPDATE transactions
SET account = COALESCE((SELECT account FROM positions WHERE positions.asset_id = transactions.asset_id), '默认账户')
WHERE account = '' OR account = '默认账户';

INSERT OR IGNORE INTO account_positions(asset_id, account, quantity, cost, stop_loss, take_profit, updated_at)
SELECT asset_id, COALESCE(NULLIF(account,''), '默认账户'), quantity, cost, stop_loss, take_profit, updated_at
FROM positions;

INSERT OR IGNORE INTO account_position_bases(asset_id, account, quantity, cost, stop_loss, take_profit, updated_at)
SELECT pb.asset_id, COALESCE(NULLIF(p.account,''), '默认账户'), pb.quantity, pb.cost, pb.stop_loss, pb.take_profit, pb.updated_at
FROM position_bases pb
LEFT JOIN positions p ON p.asset_id = pb.asset_id;

CREATE TABLE IF NOT EXISTS account_transfers (
  id TEXT PRIMARY KEY,
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  from_account TEXT NOT NULL,
  to_account TEXT NOT NULL,
  transfer_date TEXT NOT NULL,
  quantity REAL NOT NULL,
  cost REAL NOT NULL,
  fee REAL NOT NULL DEFAULT 0,
  note TEXT,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CHECK (from_account <> to_account)
);

CREATE INDEX IF NOT EXISTS idx_account_transfers_asset_date ON account_transfers(asset_id, transfer_date, id);
