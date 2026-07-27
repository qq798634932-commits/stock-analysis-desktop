CREATE TABLE IF NOT EXISTS assets (
  id TEXT PRIMARY KEY,
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  market TEXT NOT NULL,
  exchange TEXT NOT NULL,
  industry TEXT,
  pinyin TEXT,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS quotes (
  asset_id TEXT PRIMARY KEY REFERENCES assets(id) ON DELETE CASCADE,
  price REAL NOT NULL,
  change REAL NOT NULL,
  change_percent REAL NOT NULL,
  high REAL NOT NULL,
  low REAL NOT NULL,
  amount REAL NOT NULL,
  turnover REAL,
  pe REAL,
  pb REAL,
  source TEXT NOT NULL,
  fetched_at TEXT NOT NULL,
  trading_day TEXT NOT NULL,
  cached INTEGER NOT NULL DEFAULT 0,
  cache_expire_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS klines (
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  period TEXT NOT NULL,
  trade_date TEXT NOT NULL,
  open REAL NOT NULL,
  high REAL NOT NULL,
  low REAL NOT NULL,
  close REAL NOT NULL,
  volume REAL NOT NULL,
  amount REAL NOT NULL,
  source TEXT NOT NULL,
  fetched_at TEXT NOT NULL,
  trading_day TEXT NOT NULL,
  cached INTEGER NOT NULL DEFAULT 0,
  cache_expire_at TEXT NOT NULL,
  PRIMARY KEY (asset_id, period, trade_date)
);

CREATE TABLE IF NOT EXISTS watchlist_groups (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS watchlist_items (
  asset_id TEXT PRIMARY KEY REFERENCES assets(id) ON DELETE CASCADE,
  group_id TEXT NOT NULL REFERENCES watchlist_groups(id) ON DELETE CASCADE,
  alarm TEXT,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS positions (
  asset_id TEXT PRIMARY KEY REFERENCES assets(id) ON DELETE CASCADE,
  quantity REAL NOT NULL,
  cost REAL NOT NULL,
  account TEXT,
  stop_loss REAL,
  take_profit REAL,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS transactions (
  id TEXT PRIMARY KEY,
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  side TEXT NOT NULL CHECK (side IN ('buy','sell')),
  trade_date TEXT NOT NULL,
  price REAL NOT NULL,
  quantity REAL NOT NULL,
  fee REAL NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS alert_rules (
  id TEXT PRIMARY KEY,
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  rule_type TEXT NOT NULL,
  threshold REAL NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS signals (
  id TEXT PRIMARY KEY,
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  signal_type TEXT NOT NULL,
  direction TEXT NOT NULL,
  strength REAL NOT NULL,
  reason TEXT NOT NULL,
  trigger_price REAL NOT NULL,
  invalid_price REAL NOT NULL,
  created_at TEXT NOT NULL,
  data_timestamp TEXT NOT NULL,
  payload_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS backtest_runs (
  id TEXT PRIMARY KEY,
  asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  strategy TEXT NOT NULL,
  created_at TEXT NOT NULL,
  payload_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS analysis_reports (
  id TEXT PRIMARY KEY,
  asset_id TEXT,
  report_type TEXT NOT NULL,
  title TEXT NOT NULL,
  created_at TEXT NOT NULL,
  payload_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS research_items (
  id TEXT PRIMARY KEY,
  asset_id TEXT REFERENCES assets(id) ON DELETE SET NULL,
  type TEXT NOT NULL,
  title TEXT NOT NULL,
  summary TEXT NOT NULL,
  impact TEXT NOT NULL,
  url TEXT,
  published_at TEXT,
  source TEXT NOT NULL DEFAULT 'seed'
);

CREATE TABLE IF NOT EXISTS tasks (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  type TEXT NOT NULL,
  status TEXT NOT NULL,
  schedule TEXT NOT NULL,
  channel TEXT NOT NULL,
  next_run_at TEXT
);

CREATE TABLE IF NOT EXISTS task_runs (
  id TEXT PRIMARY KEY,
  task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  status TEXT NOT NULL,
  started_at TEXT NOT NULL,
  finished_at TEXT,
  message TEXT,
  duration_ms INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value_json TEXT NOT NULL,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
