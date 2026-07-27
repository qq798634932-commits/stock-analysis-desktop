ALTER TABLE corporate_actions ADD COLUMN tax_per_share REAL NOT NULL DEFAULT 0;

-- Existing historical rows keep their recorded total tax. New and edited rows calculate tax_per_share from ex-date holdings.
UPDATE corporate_actions
SET tax_per_share = CASE
  WHEN action_type = 'dividend' AND tax_amount > 0 THEN tax_amount / NULLIF((SELECT quantity FROM positions WHERE positions.asset_id = corporate_actions.asset_id), 0)
  ELSE 0
END
WHERE tax_per_share = 0;
