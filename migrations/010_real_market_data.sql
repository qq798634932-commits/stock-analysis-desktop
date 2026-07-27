-- Production market-data chain: no synthetic fallback values.
UPDATE realtime_refresh_config
SET source_priority_json = '["eastmoney","cache"]'
WHERE source_priority_json LIKE '%fallback%' OR source_priority_json LIKE '%mock%';

INSERT OR IGNORE INTO tasks(id, name, type, status, schedule, channel, next_run_at)
VALUES
  ('task-market-catalog', '证券主数据同步', '主数据', 'idle', '每周日 18:00 / 手动', '本地 SQLite', NULL),
  ('task-tushare-eod', 'Tushare 收盘后同步', '收盘数据', 'idle', '交易日 15:30 后 / 手动', '本地 SQLite', NULL);
