package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestRealtimeRefreshAPI(t *testing.T) {
	app, err := New(Config{
		DBPath:          filepath.Join(t.TempDir(), "app.db"),
		MigrationsDir:   filepath.Join("..", "..", "migrations"),
		Python:          "python3",
		SidecarPath:     filepath.Join("..", "..", "analysis", "sidecar.py"),
		DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	router := app.Router()

	config := getJSON[RealtimeRefreshConfig](t, router, "/api/realtime-refresh/config")
	if config.Scope == "" || config.IntervalSeconds == 0 {
		t.Fatalf("unexpected default config: %+v", config)
	}

	config.Enabled = false
	config.Scope = "all"
	config.SourcePriority = []string{"cache"}
	config.DataSources = nil
	config.CacheTtlSeconds = 30
	saved := postJSON[RealtimeRefreshConfig](t, router, "/api/realtime-refresh/config", config)
	if saved.Scope != "all" || len(saved.SourcePriority) != 1 || saved.SourcePriority[0] != "cache" {
		t.Fatalf("unexpected saved config: %+v", saved)
	}
	cacheTime := time.Now()
	if err := app.saveMarketSnapshot(MarketSnapshot{
		Market: "A股", Indices: []IndexQuote{{Name: "上证指数", Value: 3200, ChangePercent: 0.1}},
		Breadth: MarketBreadth{Up: 1, Down: 1, Amount: 1, Temperature: 50}, Sectors: []SectorRank{}, HotStocks: []Asset{},
		Source: "eastmoney_test_cache", FetchedAt: cacheTime.Format(time.RFC3339), TradingDay: cacheTime.Format("2006-01-02"),
		CacheExpireAt: cacheTime.Add(time.Minute).Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("save market cache: %v", err)
	}

	run := postJSON[TaskRun](t, router, "/api/realtime-refresh/run", map[string]string{"scope": "all"})
	if run.Status != "success" || run.FailureCount != 0 {
		t.Fatalf("unexpected refresh run: %+v", run)
	}
	if run.Source == "fallback" || run.Source == "mock" {
		t.Fatalf("production refresh must not generate synthetic sources: %+v", run)
	}

	status := getJSON[RefreshStatus](t, router, "/api/realtime-refresh/status")
	if status.LastRunAt == "" {
		t.Fatalf("unexpected refresh status: %+v", status)
	}

	logs := getJSON[TaskLogPage](t, router, "/api/task-logs?taskId=task-realtime-refresh")
	if logs.Total == 0 || len(logs.Rows) == 0 {
		t.Fatalf("unexpected task logs: %+v", logs)
	}
}

func TestDataSourceConfigAPI(t *testing.T) {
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

	configs := getJSON[[]DataSourceConfig](t, router, "/api/data-sources")
	if len(configs) != 7 || configs[0].ID != "eastmoney" || !configs[0].Enabled || configs[1].ID != "akshare" || configs[1].Enabled || configs[2].ID != "cninfo" || configs[3].ID != "tencent" || configs[4].ID != "tdx" {
		t.Fatalf("unexpected default data source configs: %+v", configs)
	}
	configs[5].Enabled = true
	configs[5].BaseURL = "https://query1.finance.yahoo.com"
	saved := putJSON[[]DataSourceConfig](t, router, "/api/data-sources", configs)
	if len(saved) != 7 || !saved[5].Enabled || saved[5].BaseURL != "https://query1.finance.yahoo.com" {
		t.Fatalf("unexpected saved data source configs: %+v", saved)
	}
	if saved[6].APIKey != "" {
		t.Fatalf("data source API key must never be returned")
	}

	configs[5].Enabled = false
	_ = putJSON[[]DataSourceConfig](t, router, "/api/data-sources", configs)
	result := postJSON[DataSourceTestResult](t, router, "/api/data-sources/test", map[string]string{"id": "yfinance"})
	if result.Status != "disabled" || result.OK {
		t.Fatalf("expected disabled data source test result, got %+v", result)
	}
}

func TestSyncMarketCatalogPaginatesToAdvertisedTotal(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if got := request.URL.Query().Get("pz"); got != "100" {
			t.Errorf("unexpected page size: %s", got)
		}
		page, err := strconv.Atoi(request.URL.Query().Get("pn"))
		if err != nil {
			t.Fatalf("invalid page: %v", err)
		}
		requestCount++
		start := (page - 1) * 100
		rows := make([]map[string]any, 0, 100)
		for index := start; index < start+100 && index < 250; index++ {
			rows = append(rows, map[string]any{
				"f12": fmt.Sprintf("%06d", 600001+index), "f13": 1, "f14": fmt.Sprintf("标的%d", index+1), "f100": "测试行业",
			})
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{"data": map[string]any{"total": 250, "diff": rows}})
	}))
	defer server.Close()

	app, err := New(Config{
		DBPath:          filepath.Join(t.TempDir(), "app.db"),
		MigrationsDir:   filepath.Join("..", "..", "migrations"),
		Python:          "python3",
		SidecarPath:     filepath.Join("..", "..", "analysis", "sidecar.py"),
		DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	configs, err := app.GetDataSourceConfigs()
	if err != nil {
		t.Fatalf("get data sources: %v", err)
	}
	for index := range configs {
		if configs[index].ID == "eastmoney" {
			configs[index].BaseURL = server.URL
		}
	}
	if _, err := app.SaveDataSourceConfigs(configs); err != nil {
		t.Fatalf("save data sources: %v", err)
	}

	result, err := app.SyncMarketCatalog(context.Background())
	if err != nil {
		t.Fatalf("sync catalog: %v", err)
	}
	if result.Upserted != 250 || requestCount != 3 {
		t.Fatalf("unexpected pagination result=%+v requests=%d", result, requestCount)
	}
	var count int
	if err := app.db.QueryRow(`SELECT COUNT(1) FROM assets`).Scan(&count); err != nil {
		t.Fatalf("count catalog assets: %v", err)
	}
	if count != 250 {
		t.Fatalf("expected 250 catalog assets, got %d", count)
	}
}

func TestEastMoneyDelayBaseURL(t *testing.T) {
	delayURL, ok := eastMoneyDelayBaseURL("https://push2.eastmoney.com")
	if !ok || delayURL != "https://push2delay.eastmoney.com" {
		t.Fatalf("unexpected delay URL: %s ok=%v", delayURL, ok)
	}
	customURL, ok := eastMoneyDelayBaseURL("https://market.example.com")
	if ok || customURL != "https://market.example.com" {
		t.Fatalf("custom endpoint must not be rewritten: %s ok=%v", customURL, ok)
	}
}

func TestImportAExchangeRecognizesBeijingCodes(t *testing.T) {
	for _, code := range []string{"920305", "430047", "830799"} {
		if exchange := importAExchange(code); exchange != "BJ" {
			t.Fatalf("expected %s to use BJ, got %s", code, exchange)
		}
	}
	if importAExchange("600036") != "SH" || importAExchange("300750") != "SZ" {
		t.Fatal("Shanghai or Shenzhen exchange detection regressed")
	}
}

func TestResearchItemsReturnsEmptyArrayInsteadOfNull(t *testing.T) {
	app, err := New(Config{
		DBPath:          filepath.Join(t.TempDir(), "app.db"),
		MigrationsDir:   filepath.Join("..", "..", "migrations"),
		Python:          "python3",
		SidecarPath:     filepath.Join("..", "..", "analysis", "sidecar.py"),
		DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	items := getJSON[[]ResearchItem](t, app.Router(), "/api/research?assetId=000001.SZ")
	if items == nil || len(items) != 0 {
		t.Fatalf("expected non-nil empty research list, got %#v", items)
	}
}

func TestMarketSnapshotUsesEastMoneyAndPersistsRealCache(t *testing.T) {
	indexRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/api/qt/ulist.np/get":
			indexRequests++
			_ = json.NewEncoder(writer).Encode(map[string]any{"data": map[string]any{"diff": []map[string]any{
				{"f2": 3200.25, "f3": 0.8, "f6": 600000000000.0, "f14": "上证指数", "f104": 1200, "f105": 900, "f106": 50},
				{"f2": 10500.5, "f3": -0.2, "f6": 700000000000.0, "f14": "深证成指", "f104": 1500, "f105": 1000, "f106": 80},
				{"f2": 2100.75, "f3": -0.4, "f6": 300000000000.0, "f14": "创业板指", "f104": 700, "f105": 400, "f106": 20},
			}}})
		case "/api/qt/clist/get":
			_ = json.NewEncoder(writer).Encode(map[string]any{"data": map[string]any{"diff": []map[string]any{
				{"f12": "BK0475", "f14": "银行", "f3": 1.25, "f62": 2600000000.0, "f184": 3.2, "f128": "招商银行", "f140": "600036", "f136": 2.1},
				{"f12": "BK1033", "f14": "电池", "f3": -0.75, "f62": -1200000000.0, "f184": -1.4, "f128": "宁德时代", "f140": "300750", "f136": -1.2},
			}}})
		case "/getAllStockChanges":
			_ = json.NewEncoder(writer).Encode(map[string]any{"data": map[string]any{"allstock": []map[string]any{
				{"tm": 145959, "c": "600036", "m": 1, "n": "招商银行", "t": 8201, "i": "1.25,0.032"},
				{"tm": 145958, "c": "300750", "m": 0, "n": "宁德时代", "t": 8202, "i": "-0.75,-0.018"},
			}}})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	app, err := New(Config{
		DBPath: filepath.Join(t.TempDir(), "app.db"), MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python: "python3", SidecarPath: filepath.Join("..", "..", "analysis", "sidecar.py"), DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	configs, err := app.GetDataSourceConfigs()
	if err != nil {
		t.Fatalf("get data sources: %v", err)
	}
	for index := range configs {
		if configs[index].ID == "eastmoney" {
			configs[index].BaseURL = server.URL
		}
	}
	if _, err := app.SaveDataSourceConfigs(configs); err != nil {
		t.Fatalf("save data sources: %v", err)
	}

	snapshot, err := app.GetMarketSnapshot("A股")
	if err != nil {
		t.Fatalf("get market snapshot: %v", err)
	}
	if snapshot.Cached || len(snapshot.Indices) != 3 || len(snapshot.Sectors) != 2 {
		t.Fatalf("unexpected live snapshot: %+v", snapshot)
	}
	if len(snapshot.HotEvents) != 2 || snapshot.Sectors[0].LeaderName == "" || snapshot.Sectors[0].InflowPercent == 0 {
		t.Fatalf("unexpected sector/event enrichment: %+v", snapshot)
	}
	if snapshot.Breadth.Up != 2700 || snapshot.Breadth.Down != 1900 || snapshot.Breadth.Flat != 130 || snapshot.Breadth.Amount != 13000 {
		t.Fatalf("unexpected breadth: %+v", snapshot.Breadth)
	}

	cached, err := app.GetMarketSnapshot("A股")
	if err != nil {
		t.Fatalf("get cached market snapshot: %v", err)
	}
	if !cached.Cached || cached.Source != snapshot.Source || cached.FetchedAt != snapshot.FetchedAt {
		t.Fatalf("unexpected cached snapshot: %+v", cached)
	}
	if indexRequests != 1 {
		t.Fatalf("regular snapshot read should use cache, requests=%d", indexRequests)
	}

	refreshed := postJSON[MarketSnapshot](t, app.Router(), "/api/market/snapshot/refresh", map[string]string{"market": "A股"})
	if refreshed.Cached || indexRequests != 2 {
		t.Fatalf("manual market refresh must bypass valid cache: snapshot=%+v requests=%d", refreshed, indexRequests)
	}
}

func TestLocalCatalogSearchCanAddWatchlistItem(t *testing.T) {
	app, err := New(Config{
		DBPath: filepath.Join(t.TempDir(), "app.db"), MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python: "python3", SidecarPath: filepath.Join("..", "..", "analysis", "sidecar.py"), DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	defer app.Close()
	if _, err := app.db.Exec(`INSERT INTO assets(id, code, name, market, exchange, industry, pinyin) VALUES('600036.SH','600036','招商银行','A股','SH','银行Ⅱ','zsyh')`); err != nil {
		t.Fatalf("insert asset: %v", err)
	}
	if _, err := app.db.Exec(`INSERT INTO settings(key, value_json, updated_at) VALUES(?,?,?)`, marketCatalogStatusSettingKey, `{"completedAt":"2026-07-15T10:00:00+08:00","source":"test","count":1}`, nowString()); err != nil {
		t.Fatalf("mark catalog initialized: %v", err)
	}
	assets, err := app.SearchAssets("招商银行", "A股")
	if err != nil || len(assets) != 1 || assets[0].ID != "600036.SH" {
		t.Fatalf("unexpected search result assets=%+v err=%v", assets, err)
	}
	if _, err := app.SaveWatchlistItem("600036.SH", "focus"); err != nil {
		t.Fatalf("save watchlist item: %v", err)
	}
	watchlists, err := app.GetWatchlists()
	if err != nil {
		t.Fatalf("get watchlists: %v", err)
	}
	found := false
	for _, group := range watchlists {
		if group.ID != "focus" {
			continue
		}
		for _, item := range group.Items {
			if item.AssetID == "600036.SH" && item.GroupID == "focus" {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatalf("watchlist item was not persisted: %+v", watchlists)
	}
	removed, err := app.RemoveWatchlistItem("600036.SH")
	if err != nil || !removed {
		t.Fatalf("remove watchlist item: removed=%v err=%v", removed, err)
	}
	removedAgain, err := app.RemoveWatchlistItem("600036.SH")
	if err != nil || removedAgain {
		t.Fatalf("remove missing watchlist item: removed=%v err=%v", removedAgain, err)
	}
	watchlists, err = app.GetWatchlists()
	if err != nil {
		t.Fatalf("get watchlists after remove: %v", err)
	}
	for _, group := range watchlists {
		for _, item := range group.Items {
			if item.AssetID == "600036.SH" {
				t.Fatalf("watchlist item still exists after remove: %+v", watchlists)
			}
		}
	}
}

func TestNormalizeAIProviderConfigAcceptsMiMoPreset(t *testing.T) {
	config, err := normalizeAIProviderConfig(AIProviderConfig{
		Provider: "mimo_compatible",
		BaseURL:  "https://api.xiaomimimo.com/v1",
		Model:    "mimo-v2.5-pro",
	})
	if err != nil {
		t.Fatalf("normalize MiMo config: %v", err)
	}
	if config.Provider != "mimo_compatible" || config.Model != "mimo-v2.5-pro" {
		t.Fatalf("unexpected MiMo config: %+v", config)
	}
}

func getJSON[T any](t *testing.T, handler http.Handler, path string) T {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", path, response.Code, response.Body.String())
	}
	var envelope APIResult[T]
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode GET %s: %v", path, err)
	}
	if envelope.Error != nil {
		t.Fatalf("GET %s error=%+v", path, envelope.Error)
	}
	return envelope.Data
}

func postJSON[T any](t *testing.T, handler http.Handler, path string, payload any) T {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("POST %s status=%d body=%s", path, response.Code, response.Body.String())
	}
	var envelope APIResult[T]
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode POST %s: %v", path, err)
	}
	if envelope.Error != nil {
		t.Fatalf("POST %s error=%+v", path, envelope.Error)
	}
	return envelope.Data
}

func putJSON[T any](t *testing.T, handler http.Handler, path string, payload any) T {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	request := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("PUT %s status=%d body=%s", path, response.Code, response.Body.String())
	}
	var envelope APIResult[T]
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode PUT %s: %v", path, err)
	}
	if envelope.Error != nil {
		t.Fatalf("PUT %s error=%+v", path, envelope.Error)
	}
	return envelope.Data
}
