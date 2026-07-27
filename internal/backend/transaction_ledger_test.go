package backend

import (
	"math"
	"path/filepath"
	"testing"
)

func TestTransactionEditDeleteRebuildsLedger(t *testing.T) {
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

	if _, err := app.SavePosition(Position{AssetID: "600519.SH", Quantity: 10, Cost: 100, Account: "测试账户", StopLoss: 90, TakeProfit: 130}); err != nil {
		t.Fatalf("save opening position: %v", err)
	}
	buy, err := app.SaveTransaction(Transaction{AssetID: "600519.SH", Side: "buy", Date: "2026-07-01", Price: 110, Quantity: 2, Fee: 2})
	if err != nil {
		t.Fatalf("save buy: %v", err)
	}
	sell, err := app.SaveTransaction(Transaction{AssetID: "600519.SH", Side: "sell", Date: "2026-07-02", Price: 115, Quantity: 3, Fee: 1})
	if err != nil {
		t.Fatalf("save sell: %v", err)
	}

	buy.Price = 120
	buy.Quantity = 4
	buy.Fee = 4
	updated, err := app.UpdateTransaction(buy)
	if err != nil {
		t.Fatalf("update buy: %v", err)
	}
	if updated.Price != 120 || updated.Quantity != 4 {
		t.Fatalf("unexpected updated transaction: %+v", updated)
	}
	assertLedgerPosition(t, app, "600519.SH", 11, 106)

	invalidSell := sell
	invalidSell.Quantity = 20
	if _, err := app.UpdateTransaction(invalidSell); err == nil {
		t.Fatal("expected invalid edited sell to be rejected")
	}
	assertLedgerPosition(t, app, "600519.SH", 11, 106)

	removed, err := app.RemoveTransaction(sell.ID)
	if err != nil || !removed {
		t.Fatalf("remove sell: removed=%v err=%v", removed, err)
	}
	assertLedgerPosition(t, app, "600519.SH", 14, 106)

	removed, err = app.RemoveTransaction(buy.ID)
	if err != nil || !removed {
		t.Fatalf("remove buy: removed=%v err=%v", removed, err)
	}
	assertLedgerPosition(t, app, "600519.SH", 10, 100)
}

func TestTransactionUpdateDeleteAPI(t *testing.T) {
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

	postJSON[Position](t, router, "/api/positions", Position{AssetID: "600519.SH", Quantity: 5, Cost: 100, Account: "API 测试"})
	buy := postJSON[Transaction](t, router, "/api/transactions", Transaction{AssetID: "600519.SH", Side: "buy", Date: "2026-07-01", Price: 110, Quantity: 2, Fee: 0})
	buy.Price = 120
	updated := putJSON[Transaction](t, router, "/api/transactions", buy)
	if updated.Price != 120 {
		t.Fatalf("unexpected updated transaction: %+v", updated)
	}
	if !deleteJSON[bool](t, router, "/api/transactions?id="+buy.ID) {
		t.Fatal("transaction delete endpoint returned false")
	}
	assertLedgerPosition(t, app, "600519.SH", 5, 100)
}

func assertLedgerPosition(t *testing.T, app *App, assetID string, quantity, cost float64) {
	t.Helper()
	positions, err := app.listPositions()
	if err != nil {
		t.Fatalf("list positions: %v", err)
	}
	for _, position := range positions {
		if position.AssetID != assetID {
			continue
		}
		if math.Abs(position.Quantity-quantity) > 1e-9 || math.Abs(position.Cost-cost) > 1e-9 {
			t.Fatalf("unexpected rebuilt position: %+v, want quantity=%v cost=%v", position, quantity, cost)
		}
		return
	}
	t.Fatalf("position %s is missing", assetID)
}
