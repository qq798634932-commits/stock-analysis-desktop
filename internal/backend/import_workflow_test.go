package backend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportWorkflowValidatesCommitsAndPersistsDemoCleanup(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "app.db")
	config := Config{
		DBPath:        dbPath,
		MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python:        "python3",
		SidecarPath:   filepath.Join("..", "..", "analysis", "sidecar.py"),
	}
	app, err := New(config)
	if err != nil {
		t.Fatalf("new app: %v", err)
	}

	preview, err := app.PreviewImport(ImportRequest{
		Kind: ImportKindPositions,
		Rows: []map[string]string{
			{"code": "600000", "name": "浦发银行", "quantity": "1000", "cost": "10.25", "account": "主账户"},
			{"code": "000002", "name": "测试错误", "quantity": "0", "cost": "8.10"},
		},
	})
	if err != nil {
		t.Fatalf("preview import: %v", err)
	}
	if preview.Valid != 1 || preview.Invalid != 1 || preview.Ready {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	result, err := app.CommitImport(ImportRequest{
		Kind:          ImportKindPositions,
		SourceName:    "positions.csv",
		CreateBackup:  true,
		ClearDemoData: true,
		Rows: []map[string]string{
			{"code": "600000", "name": "浦发银行", "quantity": "1000", "cost": "10.25", "account": "主账户", "stopLoss": "9.8"},
		},
	})
	if err != nil {
		t.Fatalf("commit position import: %v", err)
	}
	if result.Imported != 1 || !result.DemoDataCleared || result.Backup == nil {
		t.Fatalf("unexpected import result: %+v", result)
	}
	if _, err := os.Stat(result.Backup.Path); err != nil {
		t.Fatalf("backup was not created: %v", err)
	}
	positions, err := app.listPositions()
	if err != nil || len(positions) != 1 || positions[0].AssetID != "600000.SH" {
		t.Fatalf("unexpected imported positions: %+v, %v", positions, err)
	}
	if err := app.Close(); err != nil {
		t.Fatalf("close app: %v", err)
	}

	app, err = New(config)
	if err != nil {
		t.Fatalf("reopen app: %v", err)
	}
	defer app.Close()
	seeded, err := app.searchLocalAssets("300750", "")
	if err != nil {
		t.Fatalf("search assets: %v", err)
	}
	if len(seeded) != 0 {
		t.Fatalf("demo data was restored after cleanup: %+v", seeded)
	}

	transactions, err := app.CommitImport(ImportRequest{
		Kind:       ImportKindTransactions,
		SourceName: "trades.csv",
		Rows: []map[string]string{
			{"code": "600001", "name": "上证示例", "side": "买入", "date": "2026/07/01", "price": "8.00", "quantity": "200", "fee": "2"},
			{"code": "600001", "name": "上证示例", "side": "卖出", "date": "2026-07-02", "price": "8.50", "quantity": "50", "fee": "1"},
		},
	})
	if err != nil {
		t.Fatalf("commit transaction import: %v", err)
	}
	if transactions.Imported != 2 || len(transactions.Errors) != 0 {
		t.Fatalf("unexpected transaction import: %+v", transactions)
	}
	importedTrades, err := app.GetTransactions("600001.SH")
	if err != nil || len(importedTrades) != 2 {
		t.Fatalf("unexpected imported trades: %+v, %v", importedTrades, err)
	}
	positions, err = app.listPositions()
	if err != nil {
		t.Fatalf("list positions: %v", err)
	}
	if !hasPosition(positions, "600001.SH", 150) {
		t.Fatalf("transaction import did not recalculate position: %+v", positions)
	}

	rollback, err := app.CommitImport(ImportRequest{
		Kind: ImportKindTransactions,
		Rows: []map[string]string{
			{"code": "600002", "name": "不应写入", "side": "卖出", "date": "2026-07-03", "price": "9.00", "quantity": "1", "fee": "0"},
		},
	})
	if err != nil {
		t.Fatalf("rollback import returned infrastructure error: %v", err)
	}
	if len(rollback.Errors) != 1 || rollback.Imported != 0 {
		t.Fatalf("invalid transaction should be rejected: %+v", rollback)
	}
	missing, err := app.searchLocalAssets("600002", "")
	if err != nil {
		t.Fatalf("search rolled back asset: %v", err)
	}
	if len(missing) != 0 {
		t.Fatalf("failed transaction left partial asset data: %+v", missing)
	}
}

func TestCorporateActionImportAndBrokerReconciliation(t *testing.T) {
	app, err := New(Config{DBPath: filepath.Join(t.TempDir(), "app.db"), MigrationsDir: filepath.Join("..", "..", "migrations"), Python: "python3", SidecarPath: filepath.Join("..", "..", "analysis", "sidecar.py")})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()

	if _, err := app.CommitImport(ImportRequest{Kind: ImportKindPositions, Rows: []map[string]string{{"code": "600001", "name": "上证示例", "quantity": "100", "cost": "10", "account": "主账户"}}}); err != nil {
		t.Fatalf("import opening position: %v", err)
	}
	actions, err := app.CommitImport(ImportRequest{Kind: ImportKindCorporateActions, Rows: []map[string]string{
		{"code": "600001", "name": "上证示例", "type": "现金分红", "date": "2026-07-02", "cashPerShare": "1", "taxAmount": "10"},
		{"code": "600001", "name": "上证示例", "type": "拆股", "date": "2026-07-03", "splitRatio": "1.5"},
	}})
	if err != nil || actions.Imported != 2 || len(actions.Errors) != 0 {
		t.Fatalf("unexpected corporate action import: %+v, %v", actions, err)
	}
	storedActions, err := app.GetCorporateActions("600001.SH")
	if err != nil || len(storedActions) != 2 || storedActions[0].Type != "split" {
		t.Fatalf("unexpected stored actions: %+v, %v", storedActions, err)
	}

	if _, err := app.SaveTransaction(Transaction{AssetID: "600001.SH", Account: "主账户", Side: "buy", Date: "2026-07-04", Price: 12, Quantity: 10, Fee: 1}); err != nil {
		t.Fatalf("save local transaction: %v", err)
	}
	report, err := app.PreviewBrokerReconciliation(ReconciliationRequest{SourceName: "broker.csv", Rows: []map[string]string{
		{"code": "600001", "side": "买入", "date": "2026-07-04", "price": "12", "quantity": "10", "fee": "1", "account": "主账户"},
		{"code": "600001", "side": "卖出", "date": "2026-07-05", "price": "13", "quantity": "5", "fee": "1", "account": "主账户"},
		{"code": "600001", "side": "买入", "date": "2026-07-06", "price": "14", "quantity": "3", "fee": "0", "account": "主账户"},
	}})
	if err != nil {
		t.Fatalf("preview broker reconciliation: %v", err)
	}
	if report.Matched != 1 || report.MissingLocal != 2 || report.MissingBroker != 0 || report.Differences != 0 {
		t.Fatalf("unexpected reconciliation report: %+v", report)
	}

	report, err = app.PreviewBrokerReconciliation(ReconciliationRequest{Rows: []map[string]string{{"code": "600001", "side": "买入", "date": "2026-07-04", "price": "12.2", "quantity": "10", "fee": "1", "account": "主账户"}}})
	if err != nil || report.Differences != 1 || len(report.Records) == 0 || len(report.Records[0].Differences) == 0 {
		t.Fatalf("price difference was not reported: %+v, %v", report, err)
	}
}

func hasPosition(positions []Position, assetID string, quantity float64) bool {
	for _, position := range positions {
		if position.AssetID == assetID && position.Quantity == quantity {
			return true
		}
	}
	return false
}
