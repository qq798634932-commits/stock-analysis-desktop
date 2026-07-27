package backend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const marketSnapshotCacheKeyPrefix = "market_snapshot_cache:"

func (a *App) GetMarketSnapshot(market string) (MarketSnapshot, error) {
	return a.getMarketSnapshot(market, false)
}

// RefreshMarketSnapshot bypasses the short-lived snapshot cache for an
// explicit user refresh. If the upstream source fails, the latest persisted
// real-data snapshot is still returned and marked as stale.
func (a *App) RefreshMarketSnapshot(market string) (MarketSnapshot, error) {
	return a.getMarketSnapshot(market, true)
}

func (a *App) getMarketSnapshot(market string, force bool) (MarketSnapshot, error) {
	market = defaultString(strings.TrimSpace(market), "A股")
	if cached, ok, err := a.cachedMarketSnapshot(market); err != nil {
		return MarketSnapshot{}, err
	} else if !force && ok && !isExpired(cached.CacheExpireAt) {
		cached.Cached = true
		return cached, nil
	}

	if market != "A股" {
		return a.localCatalogSnapshot(market)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	snapshot, fetchErr := a.fetchEastMoneyAShareSnapshot(ctx)
	if fetchErr == nil {
		if err := a.saveMarketSnapshot(snapshot); err != nil {
			return MarketSnapshot{}, err
		}
		return snapshot, nil
	}

	if cached, ok, cacheErr := a.cachedMarketSnapshot(market); cacheErr != nil {
		return MarketSnapshot{}, cacheErr
	} else if ok {
		cached.Cached = true
		cached.Source = staleSource(cached.Source)
		return cached, nil
	}
	return MarketSnapshot{}, fmt.Errorf("A股整体行情获取失败: %w", fetchErr)
}

func (a *App) localCatalogSnapshot(market string) (MarketSnapshot, error) {
	now, tradingDay, expire := marketTimes()
	assets, err := a.SearchAssets("", market)
	if err != nil {
		return MarketSnapshot{}, err
	}
	hot := make([]Asset, 0, 5)
	for index, asset := range assets {
		if index >= 5 {
			break
		}
		hot = append(hot, asset)
	}
	return MarketSnapshot{
		Market: market, Indices: []IndexQuote{}, Breadth: MarketBreadth{}, Sectors: []SectorRank{}, HotEvents: []MarketEvent{},
		HotStocks: hot, Source: "local_catalog", FetchedAt: now, TradingDay: tradingDay, Cached: true, CacheExpireAt: expire,
	}, nil
}

func (a *App) fetchEastMoneyAShareSnapshot(ctx context.Context) (MarketSnapshot, error) {
	config, err := a.dataSourceConfig("eastmoney")
	if err != nil {
		return MarketSnapshot{}, err
	}
	if !config.Enabled {
		return MarketSnapshot{}, errors.New("EastMoney data source is disabled")
	}

	indexValues := url.Values{}
	indexValues.Set("ut", "bd1d9ddb04089700cf9c27f6f7426281")
	indexValues.Set("fltt", "2")
	indexValues.Set("invt", "2")
	indexValues.Set("secids", "1.000001,0.399001,0.399006")
	indexValues.Set("fields", "f12,f14,f2,f3,f6,f104,f105,f106,f124")
	var indexPayload struct {
		Data *struct {
			Diff []map[string]any `json:"diff"`
		} `json:"data"`
	}
	indexEndpoint := strings.TrimRight(config.BaseURL, "/") + "/api/qt/ulist.np/get?" + indexValues.Encode()
	indexSource := "eastmoney_realtime"
	indexErr := a.getEastMoneyJSON(ctx, indexEndpoint, &indexPayload)
	if indexErr != nil || indexPayload.Data == nil || len(indexPayload.Data.Diff) < 2 {
		if delayBase, ok := eastMoneyDelayBaseURL(config.BaseURL); ok {
			indexPayload.Data = nil
			indexEndpoint = delayBase + "/api/qt/ulist.np/get?" + indexValues.Encode()
			indexErr = a.getEastMoneyJSON(ctx, indexEndpoint, &indexPayload)
			indexSource = "eastmoney_index_delay"
		}
	}
	if indexErr != nil {
		return MarketSnapshot{}, fmt.Errorf("指数与市场宽度接口失败: %w", indexErr)
	}
	if indexPayload.Data == nil || len(indexPayload.Data.Diff) < 2 {
		return MarketSnapshot{}, errors.New("指数与市场宽度接口未返回完整数据")
	}

	indices := make([]IndexQuote, 0, len(indexPayload.Data.Diff))
	breadth := MarketBreadth{}
	for index, row := range indexPayload.Data.Diff {
		value := number(row["f2"])
		if value <= 0 {
			continue
		}
		indices = append(indices, IndexQuote{
			Name: strings.TrimSpace(str(row["f14"])), Value: round2(value), ChangePercent: round2(number(row["f3"])),
		})
		// 上证指数和深证成指分别提供沪市、深市宽度；创业板已包含在深市，不能重复累加。
		if index < 2 {
			breadth.Up += int(number(row["f104"]))
			breadth.Down += int(number(row["f105"]))
			breadth.Flat += int(number(row["f106"]))
			breadth.Amount += number(row["f6"]) / 100000000
		}
	}
	if len(indices) == 0 || breadth.Up+breadth.Down+breadth.Flat == 0 {
		return MarketSnapshot{}, errors.New("指数接口返回了无效行情")
	}
	breadth.Amount = round2(breadth.Amount)
	breadth.Temperature = int(math.Round(float64(breadth.Up) * 100 / float64(breadth.Up+breadth.Down+breadth.Flat)))

	sectors, sectorSource, err := a.fetchEastMoneySectorRanks(ctx, config.BaseURL)
	if err != nil {
		return MarketSnapshot{}, fmt.Errorf("行业板块接口失败: %w", err)
	}
	events, eventSource, eventErr := a.fetchEastMoneyMarketEvents(ctx, config.BaseURL)
	if eventErr != nil {
		events = sectorDerivedEvents(sectors)
		eventSource = "sector_rule"
	}
	assets, err := a.SearchAssets("", "A股")
	if err != nil {
		return MarketSnapshot{}, err
	}
	hot := make([]Asset, 0, 5)
	for index, asset := range assets {
		if index >= 5 {
			break
		}
		hot = append(hot, asset)
	}

	now := time.Now()
	return MarketSnapshot{
		Market: "A股", Indices: indices, Breadth: breadth, Sectors: sectors, HotEvents: events, HotStocks: hot,
		Source: indexSource + "+" + sectorSource + "+" + eventSource, FetchedAt: now.Format(time.RFC3339), TradingDay: eastMoneyTradingDay(indexPayload.Data.Diff, now),
		Cached: false, CacheExpireAt: now.Add(45 * time.Second).Format(time.RFC3339),
	}, nil
}

func eastMoneyTradingDay(rows []map[string]any, now time.Time) string {
	latest := int64(0)
	maxReasonable := now.Add(24 * time.Hour).Unix()
	for _, row := range rows {
		timestamp := int64(number(row["f124"]))
		if timestamp > latest && timestamp <= maxReasonable {
			latest = timestamp
		}
	}
	if latest > 0 {
		return time.Unix(latest, 0).In(now.Location()).Format("2006-01-02")
	}
	fallback := now
	for fallback.Weekday() == time.Saturday || fallback.Weekday() == time.Sunday {
		fallback = fallback.AddDate(0, 0, -1)
	}
	return fallback.Format("2006-01-02")
}

func (a *App) fetchEastMoneySectorRanks(ctx context.Context, baseURL string) ([]SectorRank, string, error) {
	values := url.Values{}
	values.Set("ut", "bd1d9ddb04089700cf9c27f6f7426281")
	values.Set("pz", "100")
	values.Set("po", "1")
	values.Set("np", "1")
	values.Set("fltt", "2")
	values.Set("invt", "2")
	values.Set("fid", "f62")
	values.Set("fs", "m:90+t:2")
	values.Set("fields", "f12,f14,f3,f62,f184,f128,f140,f136")

	sectorBase, source := eastMoneySectorBaseURL(baseURL)
	sectors := make([]SectorRank, 0, 500)
	seen := map[string]bool{}
	for page := 1; page <= 6; page++ {
		values.Set("pn", strconv.Itoa(page))
		var payload struct {
			Data *struct {
				Total int              `json:"total"`
				Diff  []map[string]any `json:"diff"`
			} `json:"data"`
		}
		endpoint := strings.TrimRight(sectorBase, "/") + "/api/qt/clist/get?" + values.Encode()
		if err := a.getEastMoneyJSON(ctx, endpoint, &payload); err != nil {
			if len(sectors) > 0 {
				break
			}
			return nil, source, err
		}
		if payload.Data == nil || len(payload.Data.Diff) == 0 {
			break
		}
		added := 0
		for _, row := range payload.Data.Diff {
			code := strings.TrimSpace(str(row["f12"]))
			name := strings.TrimSpace(str(row["f14"]))
			key := defaultString(code, name)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			added++
			change := round2(number(row["f3"]))
			strength := int(math.Round(50 + change*5))
			if strength < 0 {
				strength = 0
			} else if strength > 100 {
				strength = 100
			}
			sectors = append(sectors, SectorRank{
				Code: code, Name: name, ChangePercent: change,
				Inflow: round2(number(row["f62"]) / 100000000), InflowPercent: round2(number(row["f184"])),
				LeaderName: strings.TrimSpace(str(row["f128"])), LeaderCode: strings.TrimSpace(str(row["f140"])),
				LeaderChangePercent: round2(number(row["f136"])), Strength: strength,
			})
		}
		if added == 0 || len(payload.Data.Diff) < 100 || (payload.Data.Total > 0 && len(sectors) >= payload.Data.Total) {
			break
		}
	}
	if len(sectors) == 0 {
		return nil, source, errors.New("板块接口未返回数据")
	}
	return sectors, source, nil
}

func (a *App) fetchEastMoneyMarketEvents(ctx context.Context, baseURL string) ([]MarketEvent, string, error) {
	values := url.Values{}
	values.Set("type", "8201,8202,8193,4,32,64,8207,8209,8211,8213,8215,8217,8219,8221,8223")
	values.Set("ut", "7eea3edcaed734bea9cbfc24409ed989")
	values.Set("dpt", "wzchanges")
	values.Set("pageindex", "0")
	values.Set("pagesize", "80")

	eventBase, source := eastMoneyEventBaseURL(baseURL)
	var payload struct {
		Data *struct {
			Rows []struct {
				Time     int    `json:"tm"`
				Code     string `json:"c"`
				Market   int    `json:"m"`
				Name     string `json:"n"`
				TypeCode int    `json:"t"`
				Info     string `json:"i"`
			} `json:"allstock"`
		} `json:"data"`
	}
	endpoint := strings.TrimRight(eventBase, "/") + "/getAllStockChanges?" + values.Encode()
	if err := a.getEastMoneyJSON(ctx, endpoint, &payload); err != nil {
		return nil, source, err
	}
	if payload.Data == nil || len(payload.Data.Rows) == 0 {
		return nil, source, errors.New("热点事件接口未返回数据")
	}
	events := make([]MarketEvent, 0, 40)
	seen := map[string]bool{}
	for _, row := range payload.Data.Rows {
		code := strings.TrimSpace(row.Code)
		name := strings.TrimSpace(row.Name)
		if code == "" || name == "" {
			continue
		}
		change := parseEventChange(row.Info)
		eventType, impact := classifyMarketEvent(row.TypeCode, change)
		key := code + "|" + eventType
		if seen[key] {
			continue
		}
		seen[key] = true
		exchange := "SZ"
		if row.Market == 1 {
			exchange = "SH"
		}
		detail := fmt.Sprintf("%s（%s）出现%s", name, code, eventType)
		if change != 0 {
			detail += fmt.Sprintf("，事件变化 %.2f%%", change)
		}
		events = append(events, MarketEvent{
			ID: fmt.Sprintf("%s-%d-%d", code, row.Time, row.TypeCode), AssetID: code + "." + exchange,
			Code: code, Name: name, EventType: eventType, Detail: detail, Impact: impact,
			Confidence: 78, Change: round2(change), Time: formatMarketEventTime(row.Time), Source: source,
		})
		if len(events) >= 40 {
			break
		}
	}
	if len(events) == 0 {
		return nil, source, errors.New("热点事件接口返回了无效数据")
	}
	return events, source, nil
}

func eastMoneyEventBaseURL(baseURL string) (string, string) {
	parsed, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err == nil && strings.EqualFold(parsed.Hostname(), "push2.eastmoney.com") {
		parsed.Host = "push2ex.eastmoney.com"
		return strings.TrimRight(parsed.String(), "/"), "eastmoney_stock_changes"
	}
	return strings.TrimRight(baseURL, "/"), "eastmoney_stock_changes"
}

func parseEventChange(info string) float64 {
	parts := strings.Split(info, ",")
	for index := len(parts) - 1; index >= 0; index-- {
		value, err := strconv.ParseFloat(strings.TrimSpace(parts[index]), 64)
		if err != nil {
			continue
		}
		if math.Abs(value) <= 1.5 {
			return value * 100
		}
		return value
	}
	return 0
}

func classifyMarketEvent(typeCode int, change float64) (string, string) {
	switch typeCode {
	case 4:
		return "涨停异动", "偏强"
	case 32:
		return "跌停异动", "偏弱"
	case 8193, 64:
		return "大额成交异动", "中性"
	}
	if change >= 5 {
		return "快速上涨", "偏强"
	}
	if change <= -5 {
		return "快速下跌", "偏弱"
	}
	if change > 0 {
		return "盘中走强", "偏强"
	}
	if change < 0 {
		return "盘中走弱", "偏弱"
	}
	return "盘中异动", "中性"
}

func formatMarketEventTime(value int) string {
	raw := fmt.Sprintf("%06d", value)
	if len(raw) != 6 {
		return "-"
	}
	return raw[0:2] + ":" + raw[2:4] + ":" + raw[4:6]
}

func sectorDerivedEvents(sectors []SectorRank) []MarketEvent {
	events := make([]MarketEvent, 0, 12)
	for index, sector := range sectors {
		if index >= 12 {
			break
		}
		impact := "中性"
		eventType := "板块资金异动"
		if sector.Inflow > 0 {
			impact = "偏强"
		} else if sector.Inflow < 0 {
			impact = "偏弱"
		}
		events = append(events, MarketEvent{
			ID: "sector-" + sector.Code, Code: sector.Code, Name: sector.Name, EventType: eventType,
			Detail: fmt.Sprintf("%s主力净流入 %.2f 亿，板块涨跌幅 %.2f%%", sector.Name, sector.Inflow, sector.ChangePercent),
			Impact: impact, Confidence: 65, Change: sector.ChangePercent, Time: time.Now().Format("15:04:05"), Source: "sector_rule",
		})
	}
	return events
}

func eastMoneySectorBaseURL(baseURL string) (string, string) {
	if delayBase, ok := eastMoneyDelayBaseURL(baseURL); ok {
		return delayBase, "eastmoney_sector_delay"
	}
	return strings.TrimRight(baseURL, "/"), "eastmoney_sector"
}

func eastMoneyDelayBaseURL(baseURL string) (string, bool) {
	parsed, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || !strings.EqualFold(parsed.Hostname(), "push2.eastmoney.com") {
		return strings.TrimRight(baseURL, "/"), false
	}
	parsed.Host = "push2delay.eastmoney.com"
	return strings.TrimRight(parsed.String(), "/"), true
}

func (a *App) getEastMoneyJSON(ctx context.Context, endpoint string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124 Safari/537.36")
	request.Header.Set("Accept", "application/json, text/plain, */*")
	request.Header.Set("Referer", "https://quote.eastmoney.com/")
	request.Close = true
	client := &http.Client{Timeout: a.client.Timeout, Transport: &http.Transport{ForceAttemptHTTP2: false, DisableKeepAlives: true}}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		return fmt.Errorf("http %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return err
	}
	return nil
}

func (a *App) cachedMarketSnapshot(market string) (MarketSnapshot, bool, error) {
	var raw string
	err := a.db.QueryRow(`SELECT value_json FROM settings WHERE key=?`, marketSnapshotCacheKeyPrefix+market).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return MarketSnapshot{}, false, nil
	}
	if err != nil {
		return MarketSnapshot{}, false, err
	}
	var snapshot MarketSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		return MarketSnapshot{}, false, err
	}
	return snapshot, true, nil
}

func (a *App) saveMarketSnapshot(snapshot MarketSnapshot) error {
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT INTO settings(key, value_json, updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`, marketSnapshotCacheKeyPrefix+snapshot.Market, string(payload), snapshot.FetchedAt)
	return err
}
