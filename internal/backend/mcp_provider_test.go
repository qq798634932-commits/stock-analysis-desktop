package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newMCPTestApp(t *testing.T) *App {
	t.Helper()
	app, err := New(Config{
		DBPath: filepath.Join(t.TempDir(), "app.db"), MigrationsDir: filepath.Join("..", "..", "migrations"),
		Python: "python3", SidecarPath: filepath.Join("..", "..", "analysis", "sidecar.py"), DisableDemoSeed: true,
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	t.Cleanup(func() { app.Close() })
	return app
}

func TestMCPProvidersAreReadOnlyByDefault(t *testing.T) {
	app := newMCPTestApp(t)
	providers, err := app.GetMCPProviders()
	if err != nil || len(providers) != 2 {
		t.Fatalf("providers: %+v err=%v", providers, err)
	}
	if providers[0].ID != "westock_mcp" || providers[0].Scope != "read" || !providers[0].ReadOnly {
		t.Fatalf("unexpected WeStock provider: %+v", providers[0])
	}
	if providers[1].ID != "tdx_mcp" || providers[1].Scope != "mcp.read" || !providers[1].ReadOnly {
		t.Fatalf("unexpected TDX provider: %+v", providers[1])
	}
	for _, operation := range []string{"write_watchlist", "create_alert", "paper_trade"} {
		if mcpReadOperations[operation] {
			t.Fatalf("write operation must not be allowlisted: %s", operation)
		}
	}
}

func TestWeStockDatedMoneyFlowHistoryBecomesScoredEvidence(t *testing.T) {
	app := newMCPTestApp(t)
	asset := Asset{ID: "002338.SZ", Code: "002338", Name: "奥普光电", Market: "A股", Exchange: "SZ"}
	if _, err := app.db.Exec(`INSERT INTO assets(id,code,name,market,exchange) VALUES(?,?,?,?,?)`, asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange); err != nil {
		t.Fatal(err)
	}
	if err := app.saveQuote(Quote{AssetID: asset.ID, Price: 10, Amount: 2, Source: "fixture-quote", FetchedAt: "2026-07-10T15:00:00+08:00", TradingDay: "2026-07-10", CacheExpireAt: "2099-01-01T00:00:00+08:00"}); err != nil {
		t.Fatal(err)
	}
	result, err := app.buildMCPMoneyFlowEvidence(asset, MCPQueryResult{
		Source:    "腾讯自选股 MCP",
		FetchedAt: "2026-07-10T16:05:41+08:00",
		Payload: json.RawMessage(`{"data":{"code":"sz002338","data":[
			{"EndDate":"2026-06-27","MainNetFlow":"1000000","ClosePrice":"10.0"},
			{"EndDate":"2026-06-30","MainNetFlow":"-2000000","ClosePrice":"10.1"},
			{"EndDate":"2026-07-01","MainNetFlow":"3000000","ClosePrice":"10.2"},
			{"EndDate":"2026-07-02","MainNetFlow":"4000000","ClosePrice":"10.3"},
			{"EndDate":"2026-07-03","MainNetFlow":"-1000000","ClosePrice":"10.4"},
			{"EndDate":"2026-07-06","MainNetFlow":"2000000","ClosePrice":"10.5"},
			{"EndDate":"2026-07-07","MainNetFlow":"3000000","ClosePrice":"10.6"},
			{"EndDate":"2026-07-08","MainNetFlow":"4000000","ClosePrice":"10.7"},
			{"EndDate":"2026-07-09","MainNetFlow":"5000000","ClosePrice":"10.8"},
			{"EndDate":"2026-07-10","MainNetFlow":"6000000","MainInFlow":"60000000","RetailInFlow":"40000000","JumboNetFlow":"1000000","ClosePrice":"10.9"}
		]}}`),
	})
	if err != nil {
		t.Fatalf("build money-flow evidence: %v", err)
	}
	dimension := finalizeDimensionEvidence(result.Dimension)
	if dimension.Status != EvidenceAvailable || dimension.QualityStatus != "valid" {
		t.Fatalf("unexpected money-flow dimension: %+v", result.Dimension)
	}
	items := map[string]EvidenceItem{}
	for _, item := range dimension.Evidence {
		items[item.ID] = item
	}
	for _, id := range []string{"main_ratio", "three_day_main_net", "five_day_main_net", "ten_day_main_net", "flow_price_relationship"} {
		item, ok := items[id]
		if !ok || item.TradingDay != "2026-07-10" || item.ScoreContribution == nil {
			t.Fatalf("missing scored dated evidence %s: %+v", id, item)
		}
	}
	if items["main_ratio"].Source != "腾讯自选股 MCP" || items["main_ratio"].RawValue != 6.0 {
		t.Fatalf("net-flow ratio must be derived from dated flow and quote turnover: %+v", items["main_ratio"])
	}
}

func TestWeStockAggregateOnlyMoneyFlowRemainsDisplayOnly(t *testing.T) {
	app := newMCPTestApp(t)
	result, err := app.buildMCPMoneyFlowEvidence(Asset{ID: "002338.SZ"}, MCPQueryResult{
		Source:  "腾讯自选股 MCP",
		Payload: json.RawMessage(`{"data":{"sz002338":{"data":[{"EndDate":"2026-07-24","MainNetFlow":"-7887960","MainNetFlow5D":"-21298984","MainNetFlow10D":"-34144935"}]}}}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	dimension := finalizeDimensionEvidence(result.Dimension)
	if dimension.QualityStatus != "insufficient_history" || !strings.Contains(dimension.Conclusion, "已连接腾讯自选股 MCP") {
		t.Fatalf("aggregate-only payload must be a connected but unscored observation: %+v", dimension)
	}
	for _, item := range dimension.Evidence {
		if item.ScoreContribution != nil {
			t.Fatalf("aggregate-only evidence must not score: %+v", item)
		}
	}
}

func TestMoneyFlowDateRangeIsPassedToProviderTool(t *testing.T) {
	app := newMCPTestApp(t)
	arguments := buildMCPToolArguments("westock_mcp", mcpTool{InputSchema: map[string]any{
		"properties": map[string]any{
			"code": map[string]any{"type": "string"}, "start": map[string]any{"type": "string"}, "end": map[string]any{"type": "string"},
		},
	}}, MCPQueryRequest{Operation: "money_flow", AssetID: "002338.SZ", Start: "2026-06-15", End: "2026-07-26"}, app)
	if arguments["start"] != "2026-06-15" || arguments["end"] != "2026-07-26" {
		t.Fatalf("money-flow history range missing: %+v", arguments)
	}
}

func TestMCPMoneyFlowHistoryExpandsFrom45To90Days(t *testing.T) {
	app := newMCPTestApp(t)
	asset := Asset{ID: "002338.SZ", Code: "002338", Name: "奥普光电", Market: "A股", Exchange: "SZ"}
	endTime := time.Date(2026, 7, 26, 12, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	requests := []MCPQueryRequest{}
	result, err := app.fetchMCPMoneyFlowHistory(context.Background(), asset, endTime, func(_ context.Context, input MCPQueryRequest) (MCPQueryResult, error) {
		requests = append(requests, input)
		count := 5
		if len(requests) == 2 {
			count = 12
		}
		return MCPQueryResult{Source: "腾讯自选股 MCP", Payload: datedMoneyFlowPayload(t, count)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 {
		t.Fatalf("expected 45-day and 90-day requests, got %+v", requests)
	}
	if requests[0].Start != endTime.AddDate(0, 0, -45).Format("2006-01-02") ||
		requests[1].Start != endTime.AddDate(0, 0, -90).Format("2006-01-02") ||
		requests[1].End != "2026-07-26" {
		t.Fatalf("unexpected adaptive ranges: %+v", requests)
	}
	if result.Dimension.QualityStatus == "insufficient_history" || !strings.Contains(result.Dimension.Conclusion, "已自动扩展至90天") {
		t.Fatalf("90-day result should become scoreable: %+v", result.Dimension)
	}
}

func TestMCPMoneyFlowHistoryStopsAt180DaysAndRemainsUnscored(t *testing.T) {
	app := newMCPTestApp(t)
	asset := Asset{ID: "002338.SZ", Code: "002338", Name: "奥普光电", Market: "A股", Exchange: "SZ"}
	endTime := time.Date(2026, 7, 26, 12, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	requests := []MCPQueryRequest{}
	result, err := app.fetchMCPMoneyFlowHistory(context.Background(), asset, endTime, func(_ context.Context, input MCPQueryRequest) (MCPQueryResult, error) {
		requests = append(requests, input)
		return MCPQueryResult{Source: "腾讯自选股 MCP", Payload: datedMoneyFlowPayload(t, 6)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 3 || requests[2].Start != endTime.AddDate(0, 0, -180).Format("2006-01-02") {
		t.Fatalf("expected 45/90/180-day requests: %+v", requests)
	}
	dimension := finalizeDimensionEvidence(result.Dimension)
	if dimension.QualityStatus != "insufficient_history" || !strings.Contains(dimension.Conclusion, "最多180天") || dimension.EvidenceConfidence != 0 {
		t.Fatalf("short history must remain unscored after 180 days: %+v", dimension)
	}
	for _, item := range dimension.Evidence {
		if item.ScoreContribution != nil {
			t.Fatalf("short-history evidence must not score: %+v", item)
		}
	}
}

func TestMCPMoneyFlowHistoryWithNoDatedRowsStillStopsAt180Days(t *testing.T) {
	app := newMCPTestApp(t)
	calls := 0
	result, err := app.fetchMCPMoneyFlowHistory(context.Background(), Asset{ID: "002338.SZ"}, time.Date(2026, 7, 26, 0, 0, 0, 0, time.UTC), func(_ context.Context, input MCPQueryRequest) (MCPQueryResult, error) {
		calls++
		return MCPQueryResult{Source: "腾讯自选股 MCP", Payload: datedMoneyFlowPayload(t, 0)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dimension := finalizeDimensionEvidence(result.Dimension)
	if calls != 3 || dimension.Status != EvidenceAvailable || dimension.QualityStatus != "insufficient_history" ||
		!strings.Contains(dimension.Conclusion, "最多180天") || dimension.EvidenceConfidence != 0 {
		t.Fatalf("zero dated rows must remain connected but unscored after 180 days: calls=%d dimension=%+v", calls, dimension)
	}
}

func TestMCPMoneyFlowHistoryDoesNotExpandWhen45DaysAreEnough(t *testing.T) {
	app := newMCPTestApp(t)
	calls := 0
	result, err := app.fetchMCPMoneyFlowHistory(context.Background(), Asset{ID: "002338.SZ"}, time.Date(2026, 7, 26, 0, 0, 0, 0, time.UTC), func(_ context.Context, input MCPQueryRequest) (MCPQueryResult, error) {
		calls++
		return MCPQueryResult{Source: "腾讯自选股 MCP", Payload: datedMoneyFlowPayload(t, 10)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || result.Dimension.QualityStatus == "insufficient_history" {
		t.Fatalf("sufficient 45-day history should not expand: calls=%d dimension=%+v", calls, result.Dimension)
	}
}

func datedMoneyFlowPayload(t *testing.T, count int) json.RawMessage {
	t.Helper()
	rows := make([]map[string]any, 0, count)
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for index := 0; index < count; index++ {
		rows = append(rows, map[string]any{
			"EndDate":      start.AddDate(0, 0, index).Format("2006-01-02"),
			"MainNetFlow":  float64(index+1) * 1000000,
			"MainInFlow":   60000000,
			"RetailInFlow": 40000000,
			"ClosePrice":   10 + float64(index)/10,
		})
	}
	payload, err := json.Marshal(map[string]any{"data": map[string]any{"code": "sz002338", "data": rows}})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestPKCEAndBearerMetadataParsing(t *testing.T) {
	verifier := "test-verifier-with-enough-entropy-abcdefghijklmnopqrstuvwxyz"
	challenge := pkceChallenge(verifier)
	if challenge == "" || strings.Contains(challenge, "=") {
		t.Fatalf("invalid S256 challenge: %q", challenge)
	}
	header := `Bearer realm="mcp", resource_metadata="https://example.test/.well-known/oauth-protected-resource"`
	if got := bearerParameter(header, "resource_metadata"); got != "https://example.test/.well-known/oauth-protected-resource" {
		t.Fatalf("unexpected resource metadata: %q", got)
	}
	if tokenLifetime(60) != time.Minute || tokenLifetime(0) != time.Hour {
		t.Fatal("token lifetime must honor a provider expiry and only default when omitted")
	}
}

func TestOAuthDiscoveryDCRAndReadScope(t *testing.T) {
	app := newMCPTestApp(t)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mcp":
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+server.URL+`/resource"`)
			w.WriteHeader(http.StatusUnauthorized)
		case "/resource":
			writeFixtureJSON(w, map[string]any{"authorization_servers": []string{server.URL}})
		case "/.well-known/oauth-authorization-server":
			writeFixtureJSON(w, map[string]any{
				"issuer": server.URL, "authorization_endpoint": server.URL + "/authorize", "token_endpoint": server.URL + "/token",
				"registration_endpoint": server.URL + "/register", "scopes_supported": []string{"read", "write"},
			})
		case "/register":
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"token_endpoint_auth_method":"none"`) {
				t.Errorf("DCR did not request a public PKCE client: %s", body)
			}
			writeFixtureJSON(w, map[string]any{"client_id": "test-client"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	if _, err := app.db.Exec(`UPDATE mcp_providers SET mcp_url=?, oauth_issuer='', authorization_endpoint='', token_endpoint='', registration_endpoint='', client_id=NULL WHERE id='westock_mcp'`, server.URL+"/mcp"); err != nil {
		t.Fatal(err)
	}
	result, err := app.StartMCPOAuth(context.Background(), "westock_mcp", "http://127.0.0.1:8765")
	if err != nil {
		t.Fatalf("start OAuth: %v", err)
	}
	parsed, _ := url.Parse(result.AuthorizationURL)
	if parsed.Path != "/authorize" || parsed.Query().Get("scope") != "read" || parsed.Query().Get("code_challenge_method") != "S256" || parsed.Query().Get("resource") != server.URL+"/mcp" {
		t.Fatalf("unexpected authorization URL: %s", result.AuthorizationURL)
	}
	if parsed.Query().Get("code_challenge") == "" || parsed.Query().Get("state") == "" {
		t.Fatalf("authorization URL is missing PKCE/state: %s", result.AuthorizationURL)
	}
}

func TestStreamableHTTPJSONAndSSE(t *testing.T) {
	app := newMCPTestApp(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		_ = json.NewDecoder(r.Body).Decode(&request)
		if r.Header.Get("Authorization") != "Bearer access" {
			t.Errorf("missing bearer token")
		}
		w.Header().Set("Mcp-Session-Id", "session-1")
		if request["method"] == "initialize" {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":\"2025-03-26\"}}\n\n")
			return
		}
		writeFixtureJSON(w, map[string]any{"jsonrpc": "2.0", "id": 2, "result": map[string]any{"tools": []any{}}})
	}))
	defer server.Close()
	provider := mcpProviderRecord{MCPProvider: MCPProvider{ID: "fixture", MCPURL: server.URL}}
	result, sessionID, err := app.mcpRPC(context.Background(), provider, "access", "", 1, "initialize", map[string]any{})
	if err != nil || sessionID != "session-1" || !strings.Contains(string(result), "protocolVersion") {
		t.Fatalf("SSE initialize result=%s session=%q err=%v", result, sessionID, err)
	}
}

func TestMappedArgumentsAndReadToolCandidates(t *testing.T) {
	app := newMCPTestApp(t)
	asset := Asset{ID: "000001.SZ", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ"}
	if _, err := app.db.Exec(`INSERT INTO assets(id,code,name,market,exchange) VALUES(?,?,?,?,?)`, asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange); err != nil {
		t.Fatal(err)
	}
	tool := mcpTool{Name: "data_kline", InputSchema: map[string]any{"properties": map[string]any{
		"code": map[string]any{"type": "string"}, "period": map[string]any{"type": "string"}, "count": map[string]any{"type": "integer"},
	}}}
	args := buildMCPToolArguments("westock_mcp", tool, MCPQueryRequest{Operation: "kline", AssetID: asset.ID, Period: "周线"}, app)
	if args["code"] != "sz000001" || args["period"] != "week" || args["count"] != 320 {
		t.Fatalf("unexpected mapped arguments: %+v", args)
	}
	for _, candidates := range mcpToolCandidates("westock_mcp", "quotes") {
		if strings.Contains(candidates, "write") || strings.Contains(candidates, "trade") || strings.Contains(candidates, "alert") {
			t.Fatalf("write tool leaked into mapping: %s", candidates)
		}
	}
}

func TestMCPAssetScopeAndCanonicalConflict(t *testing.T) {
	app := newMCPTestApp(t)
	for _, asset := range []Asset{{ID: "000001.SZ", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ"}, {ID: "600000.SH", Code: "600000", Name: "浦发银行", Market: "A股", Exchange: "SH"}} {
		if _, err := app.db.Exec(`INSERT INTO assets(id,code,name,market,exchange) VALUES(?,?,?,?,?)`, asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.db.Exec(`INSERT INTO watchlist_items(asset_id,group_id) VALUES('000001.SZ','focus')`); err != nil {
		t.Fatal(err)
	}
	if err := app.validateMCPScope(MCPQueryRequest{Operation: "quotes", AssetIDs: []string{"000001.SZ", "600000.SH"}}); err == nil {
		t.Fatal("batch scope must reject untracked securities")
	}
	if err := app.validateMCPScope(MCPQueryRequest{Operation: "quotes", AssetID: "600000.SH"}); err != nil {
		t.Fatalf("single current-view security should be allowed: %v", err)
	}
	first := json.RawMessage(`{"data":{"pe":5.20,"pb":0.61}}`)
	second := json.RawMessage(`{"result":{"pe_ttm":6.10,"pb_mrq":0.61}}`)
	if _, _, err := app.persistCanonicalFacts("westock_mcp", "fundamentals", "000001.SZ", first); err != nil {
		t.Fatal(err)
	}
	_, conflicts, err := app.persistCanonicalFacts("tdx_mcp", "fundamentals", "000001.SZ", second)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 || conflicts[0].Key != "pe" || len(conflicts[0].Sources) != 2 {
		t.Fatalf("expected one PE conflict with two sources: %+v", conflicts)
	}
}

func TestMCPFailureFallsBackToExistingRealCache(t *testing.T) {
	app := newMCPTestApp(t)
	asset := Asset{ID: "000001.SZ", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ"}
	if _, err := app.db.Exec(`INSERT INTO assets(id,code,name,market,exchange) VALUES(?,?,?,?,?)`, asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange); err != nil {
		t.Fatal(err)
	}
	quote := Quote{AssetID: asset.ID, Price: 12.5, Source: "eastmoney", FetchedAt: nowString(), TradingDay: time.Now().Format("2006-01-02"), CacheExpireAt: time.Now().Add(-time.Minute).Format(time.RFC3339)}
	if err := app.saveQuote(quote); err != nil {
		t.Fatal(err)
	}
	result, err := app.QueryMCP(context.Background(), MCPQueryRequest{Operation: "quotes", AssetID: asset.ID})
	if err != nil || !result.Cached || result.Provider != "local_cache" || strings.Contains(strings.ToLower(string(result.Payload)), "mock") {
		t.Fatalf("expected real cache fallback, got %+v err=%v", result, err)
	}
}

func TestMCPHTTPRejectsWriteOperations(t *testing.T) {
	app := newMCPTestApp(t)
	request := httptest.NewRequest(http.MethodPost, "/api/mcp/query", bytes.NewBufferString(`{"operation":"paper_trade","assetId":"000001.SZ"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	app.Router().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"code":"mcp_read_only"`) {
		t.Fatalf("write operation was not explicitly rejected: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func writeFixtureJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
