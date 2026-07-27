package backend

import (
	"math"
	"path/filepath"
	"testing"
)

func TestCorporateActionsRebuildLedgerAndRealizedIncome(t *testing.T) {
	app, err := New(Config{
		DBPath:        filepath.Join(t.TempDir(), "app.db"),
		MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python:        "python3",
		SidecarPath:   filepath.Join("..", "..", "analysis", "sidecar.py"),
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()

	if _, err := app.SavePosition(Position{AssetID: "600519.SH", Quantity: 100, Cost: 10, Account: "主账户"}); err != nil {
		t.Fatalf("save opening position: %v", err)
	}
	if _, err := app.SaveTransaction(Transaction{AssetID: "600519.SH", Side: "buy", Date: "2026-07-01", Price: 12, Quantity: 50, Fee: 2}); err != nil {
		t.Fatalf("save buy: %v", err)
	}
	dividend, err := app.SaveCorporateAction(CorporateAction{AssetID: "600519.SH", Type: "dividend", Date: "2026-07-02", CashPerShare: 1, TaxAmount: 10})
	if err != nil {
		t.Fatalf("save dividend: %v", err)
	}
	split, err := app.SaveCorporateAction(CorporateAction{AssetID: "600519.SH", Type: "split", Date: "2026-07-03", SplitRatio: 1.5, Note: "10 转 5"})
	if err != nil {
		t.Fatalf("save split: %v", err)
	}
	if _, err := app.SaveTransaction(Transaction{AssetID: "600519.SH", Side: "sell", Date: "2026-07-04", Price: 9, Quantity: 60, Fee: 1}); err != nil {
		t.Fatalf("save sell: %v", err)
	}

	assertLedgerPosition(t, app, "600519.SH", 165, 7.12)
	assertLedgerIncome(t, app, "600519.SH", 111.8, 140, 2)

	split.SplitRatio = 2
	if _, err := app.UpdateCorporateAction(split); err != nil {
		t.Fatalf("update split: %v", err)
	}
	assertLedgerPosition(t, app, "600519.SH", 240, 5.34)
	assertLedgerIncome(t, app, "600519.SH", 218.6, 140, 2)

	removed, err := app.RemoveCorporateAction(dividend.ID)
	if err != nil || !removed {
		t.Fatalf("remove dividend: removed=%v err=%v", removed, err)
	}
	assertLedgerIncome(t, app, "600519.SH", 218.6, 0, 1)

	if _, err := app.SaveCorporateAction(CorporateAction{AssetID: "600519.SH", Type: "split", Date: "2026-07-05", SplitRatio: 0}); err == nil {
		t.Fatal("expected invalid split ratio to fail")
	}
}

func TestCorporateActionAPI(t *testing.T) {
	app, err := New(Config{
		DBPath:        filepath.Join(t.TempDir(), "app.db"),
		MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python:        "python3",
		SidecarPath:   filepath.Join("..", "..", "analysis", "sidecar.py"),
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	router := app.Router()
	postJSON[Position](t, router, "/api/positions", Position{AssetID: "600519.SH", Quantity: 10, Cost: 100, Account: "API 测试"})
	action := postJSON[CorporateAction](t, router, "/api/corporate-actions", CorporateAction{AssetID: "600519.SH", Type: "dividend", Date: "2026-07-01", CashPerShare: 2, TaxAmount: 1})
	if action.ID == "" || action.CashPerShare != 2 {
		t.Fatalf("unexpected created action: %+v", action)
	}
	action.CashPerShare = 3
	updated := putJSON[CorporateAction](t, router, "/api/corporate-actions", action)
	if updated.CashPerShare != 3 {
		t.Fatalf("unexpected updated action: %+v", updated)
	}
	if !deleteJSON[bool](t, router, "/api/corporate-actions?id="+action.ID) {
		t.Fatal("corporate action delete endpoint returned false")
	}
}

func TestDividendTaxIsAllocatedAcrossAccounts(t *testing.T) {
	app, err := New(Config{
		DBPath:        filepath.Join(t.TempDir(), "app.db"),
		MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python:        "python3",
		SidecarPath:   filepath.Join("..", "..", "analysis", "sidecar.py"),
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()

	if _, err := app.SavePosition(Position{AssetID: "600519.SH", Account: "主账户", Quantity: 100, Cost: 10}); err != nil {
		t.Fatalf("save primary position: %v", err)
	}
	if _, err := app.SavePosition(Position{AssetID: "600519.SH", Account: "长期账户", Quantity: 50, Cost: 12}); err != nil {
		t.Fatalf("save long position: %v", err)
	}
	action, err := app.SaveCorporateAction(CorporateAction{AssetID: "600519.SH", Type: "dividend", Date: "2026-07-02", CashPerShare: 1, TaxAmount: 30})
	if err != nil {
		t.Fatalf("save dividend: %v", err)
	}
	if math.Abs(action.TaxPerShare-0.2) > 1e-9 {
		t.Fatalf("unexpected tax per share: %+v", action)
	}

	states, err := app.ledgerStates()
	if err != nil {
		t.Fatalf("ledger states: %v", err)
	}
	if math.Abs(states["600519.SH"].DividendIncome-120) > 1e-9 {
		t.Fatalf("dividend tax must be deducted once across accounts: %+v", states["600519.SH"])
	}
}

func TestDividendTaxTemplateIsAppliedAndManualTaxWins(t *testing.T) {
	app, err := New(Config{DBPath: filepath.Join(t.TempDir(), "app.db"), MigrationsDir: filepath.Join("..", "..", "migrations"), Python: "python3", SidecarPath: filepath.Join("..", "..", "analysis", "sidecar.py")})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	if _, err := app.SavePosition(Position{AssetID: "600519.SH", Account: "主账户", Quantity: 100, Cost: 10}); err != nil {
		t.Fatalf("save position: %v", err)
	}
	rule, err := app.SaveDividendTaxRule(DividendTaxRule{Name: "A股示例税率", Market: "A股", Rate: 0.2, EffectiveFrom: "2026-01-01", Enabled: true})
	if err != nil {
		t.Fatalf("save tax rule: %v", err)
	}
	auto, err := app.SaveCorporateAction(CorporateAction{AssetID: "600519.SH", Type: "dividend", Date: "2026-07-02", CashPerShare: 1, TaxMode: "auto"})
	if err != nil {
		t.Fatalf("save automatic dividend: %v", err)
	}
	if auto.TaxRuleID != rule.ID || math.Abs(auto.TaxAmount-20) > 1e-9 || math.Abs(auto.TaxRate-0.2) > 1e-9 {
		t.Fatalf("automatic tax rule was not applied: %+v", auto)
	}
	manual, err := app.SaveCorporateAction(CorporateAction{AssetID: "600519.SH", Type: "dividend", Date: "2026-07-03", CashPerShare: 1, TaxMode: "manual", TaxAmount: 7})
	if err != nil {
		t.Fatalf("save manual dividend: %v", err)
	}
	if manual.TaxRuleID != "" || manual.TaxAmount != 7 {
		t.Fatalf("manual tax must not be replaced: %+v", manual)
	}
}

func assertLedgerIncome(t *testing.T, app *App, assetID string, realized, dividend float64, actionCount int) {
	t.Helper()
	states, err := app.ledgerStates()
	if err != nil {
		t.Fatalf("ledger states: %v", err)
	}
	state, ok := states[assetID]
	if !ok {
		t.Fatalf("ledger state missing for %s", assetID)
	}
	if math.Abs(state.RealizedPnl-realized) > 1e-9 || math.Abs(state.DividendIncome-dividend) > 1e-9 || state.CorporateActionCount != actionCount {
		t.Fatalf("unexpected ledger income: %+v", state)
	}
}
