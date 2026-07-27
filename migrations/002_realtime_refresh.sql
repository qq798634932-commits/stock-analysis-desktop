CREATE TABLE IF NOT EXISTS realtime_refresh_config (
  id TEXT PRIMARY KEY CHECK (id = 'default'),
  enabled INTEGER NOT NULL DEFAULT 0,
  scope TEXT NOT NULL DEFAULT 'positions',
  interval_seconds INTEGER NOT NULL DEFAULT 60,
  trading_sessions_json TEXT NOT NULL,
  source_priority_json TEXT NOT NULL,
  retry_times INTEGER NOT NULL DEFAULT 2,
  cache_ttl_seconds INTEGER NOT NULL DEFAULT 45,
  refresh_on_trading_days_only INTEGER NOT NULL DEFAULT 1,
  alert_on_risk INTEGER NOT NULL DEFAULT 1,
  updated_at TEXT NOT NULL
);

INSERT OR IGNORE INTO realtime_refresh_config (
  id,
  enabled,
  scope,
  interval_seconds,
  trading_sessions_json,
  source_priority_json,
  retry_times,
  cache_ttl_seconds,
  refresh_on_trading_days_only,
  alert_on_risk,
  updated_at
) VALUES (
  'default',
  0,
  'positions',
  60,
  '[{"start":"09:30","end":"11:30"},{"start":"13:00","end":"15:00"}]',
  '["eastmoney","cache","fallback"]',
  2,
  45,
  1,
  1,
  CURRENT_TIMESTAMP
);

INSERT OR IGNORE INTO tasks(id, name, type, status, schedule, channel, next_run_at)
VALUES('task-realtime-refresh', '自选/持仓行情刷新', '行情', 'idle', '按实时抓取配置', '本地缓存', NULL);

ALTER TABLE task_runs ADD COLUMN task_name TEXT;
ALTER TABLE task_runs ADD COLUMN scope TEXT;
ALTER TABLE task_runs ADD COLUMN source TEXT;
ALTER TABLE task_runs ADD COLUMN success_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE task_runs ADD COLUMN failure_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE task_runs ADD COLUMN failure_reason TEXT;
ALTER TABLE task_runs ADD COLUMN metadata_json TEXT;
