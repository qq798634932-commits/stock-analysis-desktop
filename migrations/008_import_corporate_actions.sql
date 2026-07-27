PRAGMA foreign_keys=OFF;

CREATE TABLE import_runs_next (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('positions', 'transactions', 'corporate_actions')),
  status TEXT NOT NULL,
  source_name TEXT,
  total_rows INTEGER NOT NULL DEFAULT 0,
  valid_rows INTEGER NOT NULL DEFAULT 0,
  imported_rows INTEGER NOT NULL DEFAULT 0,
  invalid_rows INTEGER NOT NULL DEFAULT 0,
  error_json TEXT NOT NULL DEFAULT '[]',
  backup_path TEXT,
  demo_data_cleared INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);

INSERT INTO import_runs_next(id, kind, status, source_name, total_rows, valid_rows, imported_rows, invalid_rows, error_json, backup_path, demo_data_cleared, created_at)
SELECT id, kind, status, source_name, total_rows, valid_rows, imported_rows, invalid_rows, error_json, backup_path, demo_data_cleared, created_at
FROM import_runs;

DROP TABLE import_runs;
ALTER TABLE import_runs_next RENAME TO import_runs;
CREATE INDEX IF NOT EXISTS idx_import_runs_created_at ON import_runs(created_at DESC);

PRAGMA foreign_keys=ON;
