package backend

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestPortfolioTransactionAndAlertLoop(t *testing.T) {
	app, err := New(Config{
		DBPath:        filepath.Join(t.TempDir(), "app.db"),
		MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python:        "python3",
		SidecarPath:   filepath.Join("..", "..", "analysis", "sidecar.py"),
		DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	router := app.Router()
	if _, err := app.db.Exec(`INSERT INTO assets(id, code, name, market, exchange, industry, pinyin) VALUES(?,?,?,?,?,?,?)`, "600519.SH", "600519", "贵州茅台", "A股", "SH", "白酒", ""); err != nil {
		t.Fatalf("seed test asset: %v", err)
	}
	// Portfolio behavior is tested against an explicitly persisted provider
	// quote, never a generated fallback price.
	if err := app.saveQuote(Quote{AssetID: "600519.SH", Price: 1600, PrevClose: 1580, Change: 20, ChangePercent: 1.27, High: 1610, Low: 1570, Amount: 12, Source: "test-provider", FetchedAt: nowString(), TradingDay: time.Now().Format("2006-01-02"), CacheExpireAt: time.Now().Add(time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatalf("save fixture quote: %v", err)
	}

	position := postJSON[Position](t, router, "/api/positions", Position{
		AssetID: "600519.SH", Quantity: 10, Cost: 1500, Account: "测试账户", StopLoss: 1400, TakeProfit: 1700,
	})
	if position.Quantity != 10 || position.Cost != 1500 {
		t.Fatalf("unexpected saved position: %+v", position)
	}

	buy := postJSON[Transaction](t, router, "/api/transactions", Transaction{
		AssetID: "600519.SH", Side: "buy", Date: "2026-07-10", Price: 1600, Quantity: 2, Fee: 6,
	})
	if buy.ID == "" || buy.Side != "buy" {
		t.Fatalf("unexpected buy transaction: %+v", buy)
	}

	sell := postJSON[Transaction](t, router, "/api/transactions", Transaction{
		AssetID: "600519.SH", Side: "sell", Date: "2026-07-10", Price: 1620, Quantity: 2, Fee: 6,
	})
	if sell.ID == "" || sell.Side != "sell" {
		t.Fatalf("unexpected sell transaction: %+v", sell)
	}

	transactions := getJSON[[]Transaction](t, router, "/api/transactions?assetId=600519.SH")
	if len(transactions) != 2 {
		t.Fatalf("expected two transactions, got %+v", transactions)
	}

	portfolio := getJSON[PortfolioSummary](t, router, "/api/portfolio")
	found := false
	for _, row := range portfolio.Positions {
		if row.Asset.ID == "600519.SH" {
			found = true
			if row.Position.Quantity != 10 || row.Position.Cost <= 1500 {
				t.Fatalf("transaction did not update position correctly: %+v", row.Position)
			}
		}
	}
	if !found {
		t.Fatal("saved position missing from portfolio")
	}

	rule := postJSON[AlertRule](t, router, "/api/alerts", AlertRule{
		AssetID: "600519.SH", RuleType: "price_below", Threshold: 1450, Enabled: true,
	})
	if rule.ID == "" {
		t.Fatalf("alert id was not generated: %+v", rule)
	}
	rules := getJSON[[]AlertRule](t, router, "/api/alerts?assetId=600519.SH")
	if len(rules) != 1 || rules[0].Threshold != 1450 {
		t.Fatalf("unexpected alert rules: %+v", rules)
	}
	if !deleteJSON[bool](t, router, "/api/alerts?id="+rule.ID) {
		t.Fatal("alert rule was not deleted")
	}
	if rules = getJSON[[]AlertRule](t, router, "/api/alerts?assetId=600519.SH"); len(rules) != 0 {
		t.Fatalf("deleted alert rule still returned: %+v", rules)
	}

	if !deleteJSON[bool](t, router, "/api/positions?assetId=600519.SH") {
		t.Fatal("position was not deleted")
	}
	portfolio = getJSON[PortfolioSummary](t, router, "/api/portfolio")
	for _, row := range portfolio.Positions {
		if row.Asset.ID == "600519.SH" {
			t.Fatal("deleted position still returned in portfolio")
		}
	}
}

func deleteJSON[T any](t *testing.T, handler http.Handler, path string) T {
	t.Helper()
	request := httptest.NewRequest(http.MethodDelete, path, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("DELETE %s status=%d body=%s", path, response.Code, response.Body.String())
	}
	var envelope APIResult[T]
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode DELETE %s: %v", path, err)
	}
	if envelope.Error != nil {
		t.Fatalf("DELETE %s error=%+v", path, envelope.Error)
	}
	return envelope.Data
}
