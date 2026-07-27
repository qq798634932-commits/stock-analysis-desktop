package backend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClearPortfolioPositionsBacksUpAndPreservesTransactions(t *testing.T) {
	app, err := New(Config{
		DBPath: filepath.Join(t.TempDir(), "app.db"), MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python: "python3", SidecarPath: filepath.Join("..", "..", "analysis", "sidecar.py"), DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	if _, err := app.db.Exec(`INSERT INTO assets(id, code, name, market, exchange, industry, pinyin) VALUES('000001.SZ','000001','平安银行','A股','SZ','银行','payh')`); err != nil {
		t.Fatalf("insert asset: %v", err)
	}
	if _, err := app.SavePosition(Position{AssetID: "000001.SZ", Quantity: 100, Cost: 10, Account: "测试账户"}); err != nil {
		t.Fatalf("save position: %v", err)
	}
	if _, err := app.SaveTransaction(Transaction{AssetID: "000001.SZ", Side: "buy", Date: "2026-07-15", Price: 10, Quantity: 100, Account: "测试账户"}); err != nil {
		t.Fatalf("save transaction: %v", err)
	}

	result, err := app.ClearPortfolioPositions()
	if err != nil {
		t.Fatalf("clear positions: %v", err)
	}
	if result.DeletedPositions == 0 || result.DeletedAccountPositions == 0 || !result.HistoryPreserved {
		t.Fatalf("unexpected result: %+v", result)
	}
	if _, err := os.Stat(result.Backup.Path); err != nil {
		t.Fatalf("backup not created: %v", err)
	}
	for _, table := range []string{"positions", "account_positions"} {
		var count int
		if err := app.db.QueryRow(`SELECT COUNT(1) FROM ` + table).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 0 {
			t.Fatalf("%s still contains %d rows", table, count)
		}
	}
	var transactionCount int
	if err := app.db.QueryRow(`SELECT COUNT(1) FROM transactions`).Scan(&transactionCount); err != nil {
		t.Fatalf("count transactions: %v", err)
	}
	if transactionCount != 1 {
		t.Fatalf("transactions were not preserved: %d", transactionCount)
	}
}
