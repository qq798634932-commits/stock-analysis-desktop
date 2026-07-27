package backend

import (
	"math"
	"path/filepath"
	"testing"
)

func TestMultiAccountPositionsAndTransfers(t *testing.T) {
	app, err := New(Config{DBPath: filepath.Join(t.TempDir(), "app.db"), MigrationsDir: filepath.Join("..", "..", "migrations"), Python: "python3", SidecarPath: filepath.Join("..", "..", "analysis", "sidecar.py")})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()

	if _, err := app.SavePosition(Position{AssetID: "600519.SH", Account: "主账户", Quantity: 100, Cost: 10}); err != nil {
		t.Fatalf("save main position: %v", err)
	}
	if _, err := app.SavePosition(Position{AssetID: "600519.SH", Account: "长期账户", Quantity: 50, Cost: 20}); err != nil {
		t.Fatalf("save long position: %v", err)
	}
	if _, err := app.SaveTransaction(Transaction{AssetID: "600519.SH", Account: "主账户", Side: "buy", Date: "2026-07-01", Price: 12, Quantity: 20, Fee: 0}); err != nil {
		t.Fatalf("save account buy: %v", err)
	}

	transfer, err := app.SaveAccountTransfer(AccountTransfer{AssetID: "600519.SH", FromAccount: "主账户", ToAccount: "长期账户", Date: "2026-07-02", Quantity: 40, Cost: 0, Fee: 0})
	if err != nil {
		t.Fatalf("save transfer: %v", err)
	}
	assertAccountPosition(t, app, "600519.SH", "主账户", 80, 10.333333333333334)
	assertAccountPosition(t, app, "600519.SH", "长期账户", 90, 15.703703703703704)
	assertLedgerPosition(t, app, "600519.SH", 170, 13.176470588235293)

	if _, err := app.SaveTransaction(Transaction{AssetID: "600519.SH", Account: "长期账户", Side: "sell", Date: "2026-07-03", Price: 18, Quantity: 10, Fee: 0}); err != nil {
		t.Fatalf("sell from long account: %v", err)
	}
	states, err := app.ledgerStates()
	if err != nil {
		t.Fatalf("ledger states: %v", err)
	}
	if math.Abs(states["600519.SH"].RealizedPnl-22.96) > 1e-9 {
		t.Fatalf("unexpected account realized pnl: %+v", states["600519.SH"])
	}

	if removed, err := app.RemoveAccountTransfer(transfer.ID); err != nil || !removed {
		t.Fatalf("remove transfer: removed=%v err=%v", removed, err)
	}
	assertAccountPosition(t, app, "600519.SH", "主账户", 120, 10.333333333333334)
	assertAccountPosition(t, app, "600519.SH", "长期账户", 40, 20)
}

func TestTransferUsesHistoricalSourceCostWhenCostIsOmitted(t *testing.T) {
	app, err := New(Config{DBPath: filepath.Join(t.TempDir(), "app.db"), MigrationsDir: filepath.Join("..", "..", "migrations"), Python: "python3", SidecarPath: filepath.Join("..", "..", "analysis", "sidecar.py")})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()

	if _, err := app.SavePosition(Position{AssetID: "600519.SH", Account: "主账户", Quantity: 100, Cost: 10}); err != nil {
		t.Fatalf("save opening position: %v", err)
	}
	if _, err := app.SaveTransaction(Transaction{AssetID: "600519.SH", Account: "主账户", Side: "buy", Date: "2026-07-10", Price: 20, Quantity: 100}); err != nil {
		t.Fatalf("save later buy: %v", err)
	}
	transfer, err := app.SaveAccountTransfer(AccountTransfer{AssetID: "600519.SH", FromAccount: "主账户", ToAccount: "长期账户", Date: "2026-07-05", Quantity: 20})
	if err != nil {
		t.Fatalf("save historical transfer: %v", err)
	}
	if math.Abs(transfer.Cost-10) > 1e-9 {
		t.Fatalf("transfer must use historical source cost, got %v", transfer.Cost)
	}
	assertAccountPosition(t, app, "600519.SH", "长期账户", 20, 10)
}

func assertAccountPosition(t *testing.T, app *App, assetID, account string, quantity, cost float64) {
	t.Helper()
	var gotQuantity, gotCost float64
	if err := app.db.QueryRow(`SELECT quantity, cost FROM account_positions WHERE asset_id=? AND account=?`, assetID, account).Scan(&gotQuantity, &gotCost); err != nil {
		t.Fatalf("read account position: %v", err)
	}
	if math.Abs(gotQuantity-quantity) > 1e-9 || math.Abs(gotCost-cost) > 1e-9 {
		t.Fatalf("unexpected account position %s: quantity=%v cost=%v", account, gotQuantity, gotCost)
	}
}
