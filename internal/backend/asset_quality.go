package backend

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

func validateCatalogAsset(asset Asset) error {
	asset.Code = strings.ToUpper(strings.TrimSpace(asset.Code))
	asset.Exchange = strings.ToUpper(strings.TrimSpace(asset.Exchange))
	asset.Market = strings.TrimSpace(asset.Market)
	if asset.Code == "" || strings.TrimSpace(asset.Name) == "" {
		return errors.New("code and name are required")
	}
	if asset.ID != importAssetID(asset.Code, asset.Market, asset.Exchange) {
		return errors.New("asset id does not match code and exchange")
	}
	switch asset.Market {
	case "A股":
		if !sixDigits(asset.Code) {
			return errors.New("A-share code must contain exactly six digits")
		}
		expected, ok := strictAExchange(asset.Code)
		if !ok {
			return errors.New("code prefix is not an A-share security")
		}
		if asset.Exchange != expected {
			return fmt.Errorf("exchange %s conflicts with code prefix; expected %s", asset.Exchange, expected)
		}
	case "ETF":
		if !sixDigits(asset.Code) {
			return errors.New("ETF code must contain exactly six digits")
		}
		if (asset.Exchange == "SH" && !strings.HasPrefix(asset.Code, "5")) ||
			(asset.Exchange == "SZ" && !strings.HasPrefix(asset.Code, "1")) ||
			(asset.Exchange != "SH" && asset.Exchange != "SZ") {
			return errors.New("ETF code prefix conflicts with exchange")
		}
	case "基金":
		if !sixDigits(asset.Code) || asset.Exchange != "FUND" {
			return errors.New("off-exchange fund must use a six-digit code and FUND exchange")
		}
	}
	return nil
}

func sixDigits(value string) bool {
	if len(value) != 6 {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func strictAExchange(code string) (string, bool) {
	if !sixDigits(code) {
		return "", false
	}
	switch {
	case strings.HasPrefix(code, "60"), strings.HasPrefix(code, "68"):
		return "SH", true
	case strings.HasPrefix(code, "00"), strings.HasPrefix(code, "30"):
		return "SZ", true
	case strings.HasPrefix(code, "4"), strings.HasPrefix(code, "8"), strings.HasPrefix(code, "92"):
		return "BJ", true
	default:
		return "", false
	}
}

func (a *App) recordCatalogRejection(source string, asset Asset, reason string) {
	_, _ = a.db.Exec(`
		INSERT INTO asset_catalog_rejections(source, code, name, exchange, market, reason, rejected_at)
		VALUES(?,?,?,?,?,?,?)`, source, asset.Code, asset.Name, asset.Exchange, asset.Market, reason, nowString())
}

func recordCatalogRejectionTx(tx *sql.Tx, source string, asset Asset, reason string) {
	_, _ = tx.Exec(`
		INSERT INTO asset_catalog_rejections(source, code, name, exchange, market, reason, rejected_at)
		VALUES(?,?,?,?,?,?,?)`, source, asset.Code, asset.Name, asset.Exchange, asset.Market, reason, nowString())
}

func (a *App) cleanInvalidMarketAssets() (int, error) {
	result, err := a.db.Exec(`
		DELETE FROM assets
		WHERE market IN ('A股','ETF')
		  AND NOT EXISTS (SELECT 1 FROM watchlist_items WHERE asset_id=assets.id)
		  AND NOT EXISTS (SELECT 1 FROM positions WHERE asset_id=assets.id)
		  AND NOT EXISTS (SELECT 1 FROM transactions WHERE asset_id=assets.id)
		  AND NOT EXISTS (SELECT 1 FROM corporate_actions WHERE asset_id=assets.id)
		  AND NOT EXISTS (SELECT 1 FROM account_transfers WHERE asset_id=assets.id)
		  AND NOT EXISTS (SELECT 1 FROM alert_rules WHERE asset_id=assets.id)
		  AND (
			length(code) <> 6
			OR code GLOB '*[^0-9]*'
			OR id <> code || '.' || exchange
			OR (market='A股' AND NOT (
				(exchange='SH' AND (substr(code,1,2)='60' OR substr(code,1,2)='68'))
				OR (exchange='SZ' AND (substr(code,1,2)='00' OR substr(code,1,2)='30'))
				OR (exchange='BJ' AND (substr(code,1,1)='4' OR substr(code,1,1)='8' OR substr(code,1,2)='92'))
			))
			OR (market='ETF' AND NOT (
				(exchange='SH' AND substr(code,1,1)='5')
				OR (exchange='SZ' AND substr(code,1,1)='1')
			))
		  )`)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	return int(count), err
}
