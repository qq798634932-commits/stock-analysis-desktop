INSERT OR IGNORE INTO tasks(id, name, type, status, schedule, channel, next_run_at)
VALUES(
  'task-analysis-evidence',
  '跟踪标的证据同步',
  '研究数据',
  'idle',
  '按需 / 手动',
  '本地 SQLite',
  NULL
);
