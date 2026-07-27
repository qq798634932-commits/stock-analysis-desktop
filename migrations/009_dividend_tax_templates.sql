CREATE TABLE IF NOT EXISTS dividend_tax_rules (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  market TEXT NOT NULL DEFAULT '全部',
  rate REAL NOT NULL CHECK (rate >= 0 AND rate <= 1),
  effective_from TEXT,
  effective_to TEXT,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_dividend_tax_rules_lookup
ON dividend_tax_rules(market, enabled, effective_from, effective_to);

ALTER TABLE corporate_actions ADD COLUMN tax_mode TEXT NOT NULL DEFAULT 'manual';
ALTER TABLE corporate_actions ADD COLUMN tax_rule_id TEXT;
ALTER TABLE corporate_actions ADD COLUMN tax_rate REAL NOT NULL DEFAULT 0;
